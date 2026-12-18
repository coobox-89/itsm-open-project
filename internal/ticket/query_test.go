package ticket_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func mustCreate(t *testing.T, svc *ticket.Service, tenant string, in ticket.CreateInput) ticket.Ticket {
	t.Helper()
	tk, err := svc.Create(context.Background(), tenant, "test", in)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// setStatus drives a ticket through its process, along the shortest way,
// until it has the given status. It moves quietly, so the stage
// requirements (covered by the process tests) do not get in the way of the
// list tests.
func setStatus(t *testing.T, svc *ticket.Service, tenant, id, status string) {
	t.Helper()
	ctx := context.Background()
	tk, err := svc.Get(ctx, tenant, id)
	if err != nil {
		t.Fatal(err)
	}
	wf, err := svc.TenantWorkflow(ctx, tenant, tk.Type)
	if err != nil {
		t.Fatal(err)
	}
	prev := map[string]string{tk.Stage: ""}
	queue, goal := []string{tk.Stage}, ""
	for len(queue) > 0 && goal == "" {
		cur := queue[0]
		queue = queue[1:]
		st, _ := wf.Stage(cur)
		for _, n := range st.Next {
			ns, _ := wf.Stage(n)
			if _, seen := prev[n]; seen || ns.Kind == "approval" {
				continue
			}
			prev[n] = cur
			if ns.Status == status {
				goal = n
				break
			}
			queue = append(queue, n)
		}
	}
	if goal == "" {
		t.Fatalf("no way to %s from %s", status, tk.Stage)
	}
	var path []string
	for k := goal; k != tk.Stage; k = prev[k] {
		path = append([]string{k}, path...)
	}
	for _, st := range path {
		if _, err := svc.Update(ticket.Quiet(ctx), tenant, "test", id, ticket.UpdateInput{Stage: &st}); err != nil {
			t.Fatalf("to %s: %v", st, err)
		}
	}
}

func search(t *testing.T, svc *ticket.Service, tenant string, q ticket.Query) ticket.Page {
	t.Helper()
	p, err := svc.Search(context.Background(), tenant, q)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSearchViewsSearchAndPaging(t *testing.T) {
	pool, svc := setup(t)
	tenant := newTenant(t, pool)

	vpn := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "VPN non si connette", Requester: "Anna Rossi", Priority: 2})
	mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Attività di manutenzione stampante", Requester: "Luca Bassi", Category: "Hardware", Assignee: "Giulia Ferri"})
	waiting := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Nuovo account", Type: "request", Requester: "anna.rossi@example.com"})
	done := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Password scaduta", Requester: "Marco Neri"})
	setStatus(t, svc, tenant, waiting.ID, "pending")
	setStatus(t, svc, tenant, done.ID, "resolved")

	p := search(t, svc, tenant, ticket.Query{})
	want := map[string]int{"open": 3, "unassigned": 2, "pending": 1, "done": 1, "all": 4}
	for k, v := range want {
		if p.Counts[k] != v {
			t.Errorf("count %s = %d, want %d", k, p.Counts[k], v)
		}
	}
	if p.Total != 3 || len(p.Items) != 3 {
		t.Fatalf("open view: total %d, items %d", p.Total, len(p.Items))
	}
	if o := p.OpenByType; o["incident"] != 2 || o["request"] != 1 || o["change"] != 0 {
		t.Fatalf("open by type %v", o)
	}
	// The menu counts ignore the search and the type filter of the page.
	if o := search(t, svc, tenant, ticket.Query{View: "all", Type: "change", Q: "vpn"}).OpenByType; o["incident"] != 2 {
		t.Fatalf("open by type with filters %v", o)
	}

	// Accents do not matter, every word must match, codes are found.
	if p := search(t, svc, tenant, ticket.Query{View: "all", Q: "attivita stampante"}); p.Total != 1 {
		t.Fatalf("accent-insensitive search found %d", p.Total)
	}
	if p := search(t, svc, tenant, ticket.Query{View: "all", Q: "attività vpn"}); p.Total != 0 {
		t.Fatalf("all terms must match, found %d", p.Total)
	}
	if p := search(t, svc, tenant, ticket.Query{View: "all", Q: strings.ToLower(vpn.Key)}); p.Total != 1 || p.Items[0].ID != vpn.ID {
		t.Fatalf("search by code %s: %+v", vpn.Key, p.Items)
	}
	if p := search(t, svc, tenant, ticket.Query{View: "all", Q: "100%_"}); p.Total != 0 {
		t.Fatalf("LIKE wildcards must be literal, found %d", p.Total)
	}

	// Requesters only ever see their own tickets, by name or address.
	own := search(t, svc, tenant, ticket.Query{View: "all", Requesters: []string{"anna rossi", "anna.rossi@example.com"}})
	if own.Total != 2 || own.Counts["all"] != 2 {
		t.Fatalf("requester sees %d tickets (counts %v)", own.Total, own.Counts)
	}
	if o := own.OpenByType; o["incident"] != 1 || o["request"] != 1 {
		t.Fatalf("requester open by type %v", o)
	}
	if none := search(t, svc, tenant, ticket.Query{View: "all", Requesters: []string{}}); none.Total != 0 {
		t.Fatalf("requester without identity sees %d tickets", none.Total)
	}

	// Pages do not overlap and cover the whole view in the chosen order.
	seen := map[string]bool{}
	for off := 0; off < 4; off += 3 {
		pg := search(t, svc, tenant, ticket.Query{View: "all", Sort: "oldest", Offset: off, Limit: 3})
		for _, it := range pg.Items {
			if seen[it.ID] {
				t.Fatalf("ticket %s on two pages", it.Key)
			}
			seen[it.ID] = true
		}
	}
	if len(seen) != 4 {
		t.Fatalf("paging covered %d of 4 tickets", len(seen))
	}
	if pg := search(t, svc, tenant, ticket.Query{View: "all", Sort: "priority"}); pg.Items[0].ID != vpn.ID {
		t.Fatalf("priority order starts with %s", pg.Items[0].Key)
	}

	for _, bad := range []ticket.Query{{View: "nope"}, {Sort: "random"}, {Q: strings.Repeat("x", 201)}} {
		var ve ticket.ValidationError
		if _, err := svc.Search(context.Background(), tenant, bad); !errors.As(err, &ve) {
			t.Fatalf("query %+v: err %v, want validation error", bad, err)
		}
	}
}

func TestSearchSLAViews(t *testing.T) {
	pool, svc := setup(t)
	tenant := newTenant(t, pool)
	mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Critico", Priority: 1})
	mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Basso", Priority: 4})
	paused := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "In attesa del cliente", Priority: 1})
	setStatus(t, svc, tenant, paused.ID, "pending")

	// Three weeks later every running clock is breached; the paused one is not.
	later := *svc
	later.Now = func() time.Time { return time.Now().Add(21 * 24 * time.Hour) }
	p := search(t, &later, tenant, ticket.Query{View: "breached"})
	if p.Total != 2 || p.Counts["breached"] != 2 || p.Counts["attention"] != 2 {
		t.Fatalf("breached view: total %d, counts %v", p.Total, p.Counts)
	}
	for _, it := range p.Items {
		if it.SLA.State != "breached" {
			t.Fatalf("%s in breached view has state %s", it.Key, it.SLA.State)
		}
		if it.ID == paused.ID {
			t.Fatal("a paused ticket is listed as breached")
		}
	}
	if p := search(t, &later, tenant, ticket.Query{View: "breached", Sort: "priority", Limit: 1}); p.Total != 2 || len(p.Items) != 1 || p.Items[0].Title != "Critico" {
		t.Fatalf("SLA view paging: total %d, items %+v", p.Total, p.Items)
	}
	if p := search(t, svc, tenant, ticket.Query{View: "breached"}); p.Total != 0 {
		t.Fatalf("fresh tickets already breached: %d", p.Total)
	}
}

// TestSearchLargeTenant loads 10,000 tickets and checks that the first page
// of the default view and a search stay fast.
func TestSearchLargeTenant(t *testing.T) {
	if testing.Short() {
		t.Skip("large dataset")
	}
	pool, svc := setup(t)
	tenant := newTenant(t, pool)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `INSERT INTO tickets (tenant_id, type, title, description, requester, category, priority, status, assignee, created_at, updated_at, resolved_at)
		SELECT $1, CASE WHEN g % 4 = 0 THEN 'request' ELSE 'incident' END,
			'Ticket di prova ' || g, 'Descrizione ' || g, 'Persona ' || (g % 300), 'Categoria ' || (g % 12),
			1 + g % 4, CASE WHEN g % 10 < 7 THEN 'resolved' WHEN g % 10 = 7 THEN 'pending' ELSE 'in_progress' END,
			CASE WHEN g % 5 = 0 THEN '' ELSE 'Agente ' || (g % 20) END,
			now() - g * interval '7 minutes', now() - g * interval '5 minutes',
			CASE WHEN g % 10 < 7 THEN now() - g * interval '3 minutes' END
		FROM generate_series(1, 10000) g`, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, at)
		SELECT tenant_id, id, s, created_at + interval '1 minute' * o FROM tickets,
			LATERAL (VALUES ('new', 0), (status, 30)) v(s, o) WHERE tenant_id = $1`, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `ANALYZE tickets; ANALYZE ticket_status_events`); err != nil {
		t.Fatal(err)
	}

	for _, q := range []ticket.Query{{}, {View: "all"}, {View: "attention"}, {View: "all", Q: "prova 99"}, {View: "all", Offset: 9000}} {
		search(t, svc, tenant, q) // warm up
		start := time.Now()
		p := search(t, svc, tenant, q)
		took := time.Since(start)
		t.Logf("%-28s total %5d in %v", fmt.Sprintf("%+v", q), p.Total, took)
		if p.Counts["all"] != 10000 && q.Q == "" {
			t.Fatalf("all = %d", p.Counts["all"])
		}
		if took > 2*time.Second {
			t.Fatalf("query %+v took %v", q, took)
		}
	}
}

func newUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var id string
	email := fmt.Sprintf("u%d@example.com", time.Now().UnixNano())
	if err := pool.QueryRow(context.Background(), `INSERT INTO users (email, name) VALUES ($1, 'Test') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSavedViews(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a, b := newTenant(t, pool), newTenant(t, pool)
	me, other := newUser(t, pool), newUser(t, pool)

	v, err := svc.SaveView(ctx, a, me, ticket.SavedView{Name: " Scaduti di rete ", View: "breached", Q: "rete", Sort: "priority"})
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != "Scaduti di rete" || v.ID == "" {
		t.Fatalf("saved %+v", v)
	}
	var ve ticket.ValidationError
	if _, err := svc.SaveView(ctx, a, me, ticket.SavedView{Name: "Scaduti di rete", View: "open"}); !errors.As(err, &ve) {
		t.Fatalf("duplicate name: err %v", err)
	}
	if _, err := svc.SaveView(ctx, a, me, ticket.SavedView{Name: "x", View: "nope"}); !errors.As(err, &ve) {
		t.Fatalf("bad view: err %v", err)
	}

	mine, _ := svc.ListViews(ctx, a, me, true)
	theirs, _ := svc.ListViews(ctx, a, other, true)
	elsewhere, _ := svc.ListViews(ctx, b, me, true)
	if len(mine) != 1 || len(theirs) != 0 || len(elsewhere) != 0 {
		t.Fatalf("views: mine %d, other user %d, other tenant %d", len(mine), len(theirs), len(elsewhere))
	}
	if err := svc.DeleteView(ctx, a, other, v.ID); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("another user deleted my view: %v", err)
	}
	if err := svc.DeleteView(ctx, b, me, v.ID); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("another tenant deleted my view: %v", err)
	}
	if err := svc.DeleteView(ctx, a, me, v.ID); err != nil {
		t.Fatal(err)
	}
}
