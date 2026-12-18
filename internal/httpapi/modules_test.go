package httpapi

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/kb"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

const modulesTenant = "00000000-0000-4000-8000-0000000000e3"

// TestCMDBAssetsKnowledge walks the three modules through the API with the
// three roles: configuration items and the impact of a fault, assets and
// their history, knowledge articles and their suggestions on tickets.
func TestCMDBAssetsKnowledge(t *testing.T) {
	url := os.Getenv("ITSM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("ITSM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateTenant(ctx, pool, modulesTenant, "Modules"); err != nil {
		t.Fatal(err)
	}
	// Start from an empty tenant on every run.
	for _, tbl := range []string{"ticket_cis", "ticket_assets", "ticket_articles", "kb_votes", "kb_article_versions", "kb_articles", "asset_events", "assets", "ci_relations", "configuration_items"} {
		if _, err := pool.Exec(ctx, `DELETE FROM `+tbl+` WHERE tenant_id = $1`, modulesTenant); err != nil {
			t.Fatal(err)
		}
	}
	cal, err := sla.DefaultItalianCalendar()
	if err != nil {
		t.Fatal(err)
	}
	svc := &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}
	a := &auth.Service{Pool: pool, Key: auth.SessionKey(strings.Repeat("m", 40)), DemoTenantID: modulesTenant}
	if err := a.EnsureDemoAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	tok := map[string]string{}
	for _, role := range []string{auth.RoleAdmin, auth.RoleAgent, auth.RoleRequester} {
		s, err := a.DemoLogin(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		tok[role] = s.AccessToken
	}
	h := New(Options{Tickets: svc, Admin: &admin.Service{Pool: pool}, Auth: a, CMDB: &cmdb.Service{Pool: pool}, KB: &kb.Service{Pool: pool}})
	adm, agent, req := tok[auth.RoleAdmin], tok[auth.RoleAgent], tok[auth.RoleRequester]
	must := func(want int, method, path, token string, body any) map[string]any {
		t.Helper()
		code, out := do(t, h, token, method, "/api/v1"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d, want %d: %v", method, path, code, want, out)
		}
		return out
	}

	// CMDB: a service relies on an application that runs on a database.
	svcCI := must(201, "POST", "/cmdb/cis", agent, map[string]any{"name": "Gestionale", "type": "service", "criticality": 1})
	app := must(201, "POST", "/cmdb/cis", agent, map[string]any{"name": "APP-ERP", "type": "application"})
	dbCI := must(201, "POST", "/cmdb/cis", agent, map[string]any{"name": "SRV-DB-01", "type": "database", "attributes": map[string]string{"Motore": "PostgreSQL"}})
	must(422, "POST", "/cmdb/cis", agent, map[string]any{"name": "srv-db-01", "type": "database"})
	must(422, "POST", "/cmdb/cis", agent, map[string]any{"name": "X", "type": "spaceship"})
	must(201, "POST", "/cmdb/relations", agent, map[string]any{"source": svcCI["id"], "target": app["id"], "kind": "depends_on"})
	must(201, "POST", "/cmdb/relations", agent, map[string]any{"source": app["id"], "target": dbCI["id"], "kind": "depends_on"})
	must(422, "POST", "/cmdb/relations", agent, map[string]any{"source": app["id"], "target": dbCI["id"], "kind": "depends_on"})
	must(422, "POST", "/cmdb/relations", agent, map[string]any{"source": app["id"], "target": app["id"], "kind": "uses"})
	detail := must(200, "GET", "/cmdb/cis/"+dbCI["id"].(string), agent, nil)
	impacted := detail["impacted"].([]any)
	if len(impacted) != 2 || impacted[0].(map[string]any)["name"] != "APP-ERP" || impacted[1].(map[string]any)["name"] != "Gestionale" {
		t.Fatalf("impact of the database: %v", impacted)
	}
	if deps := must(200, "GET", "/cmdb/cis/"+svcCI["id"].(string), agent, nil)["dependsOn"].([]any); len(deps) != 2 {
		t.Fatalf("service depends on: %v", deps)
	}
	list := must(200, "GET", "/cmdb/cis?q=postgres", agent, nil)
	if list["total"].(float64) != 1 {
		t.Fatalf("search by attribute: %v", list)
	}

	// A ticket naming the CI in its ITIL card is linked to it.
	tk := must(201, "POST", "/tickets", agent, map[string]any{"type": "incident", "title": "Il gestionale va in timeout", "description": "Timeout in apertura del gestionale per tutti",
		"requester": "Federica Conti", "fields": map[string]string{"ci": "SRV-DB-01"}})
	tid := tk["id"].(string)
	links := must(200, "GET", "/tickets/"+tid+"/cmdb", agent, nil)
	cis := links["cis"].([]any)
	if len(cis) != 1 || cis[0].(map[string]any)["impacted"].(float64) != 2 || len(cis[0].(map[string]any)["services"].([]any)) != 1 {
		t.Fatalf("ticket CIs: %v", links)
	}
	if n := must(200, "GET", "/cmdb/cis/"+dbCI["id"].(string), agent, nil)["openTickets"].(float64); n != 1 {
		t.Fatalf("open tickets on the CI: %v", n)
	}

	// Assets: assigning puts in use, the history records it.
	laptop := must(201, "POST", "/assets", agent, map[string]any{"name": "Dell Latitude", "category": "laptop", "serial": "SN-1", "assignedTo": "Anna Rossi",
		"warrantyEnd": time.Now().AddDate(0, 0, 20).Format("2006-01-02"), "cost": 1000})
	if laptop["status"] != "in_use" || !strings.HasPrefix(laptop["tag"].(string), "AST-") || laptop["warranty"] != "expiring" {
		t.Fatalf("new asset: %v", laptop)
	}
	must(422, "POST", "/assets", agent, map[string]any{"name": "Copia", "category": "laptop", "serial": "sn-1"})
	spare := must(201, "POST", "/assets", agent, map[string]any{"name": "Monitor", "category": "monitor", "tag": "mon-7"})
	if spare["tag"] != "MON-7" || spare["status"] != "in_stock" {
		t.Fatalf("spare asset: %v", spare)
	}
	laptop["assignedTo"] = ""
	for _, k := range []string{"id", "ciName", "warranty", "openTickets", "createdAt", "updatedAt", "events", "tickets"} {
		delete(laptop, k)
	}
	returned := must(200, "PUT", "/assets/"+mustID(t, must(200, "GET", "/assets?q=sn-1", agent, nil)), agent, laptop)
	if returned["status"] != "in_stock" || len(returned["events"].([]any)) < 3 {
		t.Fatalf("returned asset: %v", returned)
	}
	assets := must(200, "GET", "/assets?warranty=expiring", agent, nil)
	if assets["total"].(float64) != 1 || assets["stats"].(map[string]any)["value"].(float64) != 1000 {
		t.Fatalf("assets: %v", assets)
	}

	// The requester links a device of theirs to their own ticket, not someone else's device.
	mine := must(201, "POST", "/assets", agent, map[string]any{"name": "iPhone", "category": "phone", "assignedTo": "Anna Rossi"})
	own := must(201, "POST", "/tickets", req, map[string]any{"type": "incident", "title": "Il telefono non riceve la posta aziendale", "description": "Da ieri la posta aziendale non arriva sul telefono"})
	if items := must(200, "GET", "/me/assets", req, nil)["items"].([]any); len(items) != 1 {
		t.Fatalf("my assets: %v", items)
	}
	must(403, "POST", "/tickets/"+own["id"].(string)+"/cmdb", req, map[string]any{"kind": "asset", "id": spare["id"]})
	must(403, "POST", "/tickets/"+own["id"].(string)+"/cmdb", req, map[string]any{"kind": "ci", "id": dbCI["id"]})
	must(201, "POST", "/tickets/"+own["id"].(string)+"/cmdb", req, map[string]any{"kind": "asset", "id": mine["id"]})
	must(404, "POST", "/tickets/"+tid+"/cmdb", req, map[string]any{"kind": "asset", "id": mine["id"]})

	// Knowledge base: drafts stay internal, public articles reach requesters.
	art := must(201, "POST", "/kb/articles", agent, map[string]any{"title": "Gestionale in timeout dopo il rilascio serale", "summary": "Errore noto",
		"body": "Riavviare il pool di connessioni del gestionale quando va in timeout.", "category": "Applicazioni", "status": "published", "audience": "internal", "ticketId": tid})
	pub := must(201, "POST", "/kb/articles", agent, map[string]any{"title": "La posta non arriva sul telefono", "body": "Rimuovere e aggiungere di nuovo l'account di posta aziendale sul telefono.",
		"status": "published", "audience": "public", "tags": []string{"Posta", "telefono", "posta"}})
	if tags := pub["tags"].([]any); len(tags) != 2 {
		t.Fatalf("tags: %v", tags)
	}
	must(422, "POST", "/kb/articles", agent, map[string]any{"title": "Vuoto", "status": "published", "body": "corto"})
	draft := must(201, "POST", "/kb/articles", agent, map[string]any{"title": "Bozza sul telefono", "body": "telefono"})
	if k := must(200, "GET", "/tickets/"+tid+"/knowledge", agent, nil); len(k["linked"].([]any)) != 1 {
		t.Fatalf("article from the ticket is not linked: %v", k)
	}
	// Suggestions come from the ticket text; requesters get public ones only.
	if s := must(200, "GET", "/kb/suggest?q=gestionale+timeout", agent, nil)["items"].([]any); len(s) != 1 || s[0].(map[string]any)["id"] != art["id"] {
		t.Fatalf("agent suggestions: %v", s)
	}
	if s := must(200, "GET", "/kb/suggest?q=gestionale+timeout", req, nil)["items"].([]any); len(s) != 0 {
		t.Fatalf("requester sees an internal article: %v", s)
	}
	if k := must(200, "GET", "/tickets/"+own["id"].(string)+"/knowledge", req, nil); len(k["suggested"].([]any)) != 1 {
		t.Fatalf("requester suggestions: %v", k)
	}
	if l := must(200, "GET", "/kb/articles", req, nil); l["total"].(float64) != 1 {
		t.Fatalf("requester list: %v", l)
	}
	must(404, "GET", "/kb/articles/"+art["id"].(string), req, nil)
	must(404, "GET", "/kb/articles/"+draft["id"].(string), req, nil)
	if l := must(200, "GET", "/kb/articles?q=telefono", agent, nil); l["total"].(float64) != 2 {
		t.Fatalf("agent search: %v", l)
	}
	// One vote per person, which they can change.
	must(200, "POST", "/kb/articles/"+pub["id"].(string)+"/vote", req, map[string]any{"helpful": false})
	voted := must(200, "POST", "/kb/articles/"+pub["id"].(string)+"/vote", req, map[string]any{"helpful": true})
	if voted["helpful"].(float64) != 1 || voted["notHelpful"].(float64) != 0 {
		t.Fatalf("votes: %v", voted)
	}
	must(422, "POST", "/kb/articles/"+draft["id"].(string)+"/vote", agent, map[string]any{"helpful": true})
	// Editing the text saves a version.
	upd := must(200, "PUT", "/kb/articles/"+pub["id"].(string), agent, map[string]any{"title": "La posta non arriva sul telefono", "body": "Nuovo testo: rimuovere l'account e aggiungerlo di nuovo dalle impostazioni.",
		"status": "published", "audience": "public"})
	if upd["version"].(float64) != 2 || len(upd["versions"].([]any)) != 2 {
		t.Fatalf("versions: %v", upd)
	}

	// Roles: requesters never reach the CMDB or the register; only admins delete.
	for _, c := range []struct{ method, path string }{
		{"GET", "/cmdb/cis"}, {"POST", "/cmdb/cis"}, {"GET", "/assets"}, {"POST", "/kb/articles"},
		{"GET", "/tickets/" + own["id"].(string) + "/cmdb"}, {"POST", "/tickets/" + own["id"].(string) + "/knowledge"},
	} {
		if code, _ := do(t, h, req, c.method, "/api/v1"+c.path, map[string]any{}); code != 403 {
			t.Errorf("requester %s %s: %d, want 403", c.method, c.path, code)
		}
	}
	for _, p := range []string{"/cmdb/cis/" + app["id"].(string), "/assets/" + spare["id"].(string), "/kb/articles/" + draft["id"].(string)} {
		must(403, "DELETE", p, agent, nil)
		must(204, "DELETE", p, adm, nil)
		must(404, "DELETE", p, adm, nil)
	}
	// Removing the application removes its relations: the database impacts nothing now.
	if imp := must(200, "GET", "/cmdb/cis/"+dbCI["id"].(string), agent, nil)["impacted"].([]any); len(imp) != 0 {
		t.Fatalf("impact after delete: %v", imp)
	}
	must(200, "DELETE", "/tickets/"+tid+"/cmdb/ci/"+dbCI["id"].(string), agent, nil)

	// Row-Level Security: another workspace sees none of these records.
	other := "00000000-0000-4000-8000-0000000000e4"
	if err := db.CreateTenant(ctx, pool, other, "Other"); err != nil {
		t.Fatal(err)
	}
	cm, k := &cmdb.Service{Pool: pool}, &kb.Service{Pool: pool}
	if _, err := cm.GetCI(ctx, other, dbCI["id"].(string)); err != cmdb.ErrNotFound {
		t.Fatalf("CI visible to another workspace: %v", err)
	}
	if _, err := cm.GetAsset(ctx, other, mine["id"].(string)); err != cmdb.ErrNotFound {
		t.Fatalf("asset visible to another workspace: %v", err)
	}
	if _, err := k.Get(ctx, other, pub["id"].(string), "x", false); err != kb.ErrNotFound {
		t.Fatalf("article visible to another workspace: %v", err)
	}
	if p, err := k.List(ctx, other, kb.Query{}); err != nil || p.Total != 0 {
		t.Fatalf("articles listed in another workspace: %v %v", p.Total, err)
	}
	if err := cm.Link(ctx, other, "x", tid, cmdb.LinkCI, dbCI["id"].(string)); err != cmdb.ErrNotFound {
		t.Fatalf("link across workspaces: %v", err)
	}
}

func mustID(t *testing.T, page map[string]any) string {
	t.Helper()
	items := page["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one item: %v", page)
	}
	return items[0].(map[string]any)["id"].(string)
}
