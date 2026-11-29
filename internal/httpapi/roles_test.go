package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

const rolesTenant = "00000000-0000-4000-8000-0000000000e2"

func rolesServer(t *testing.T) (http.Handler, map[string]string) {
	t.Helper()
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
	if err := db.CreateTenant(ctx, pool, rolesTenant, "Roles"); err != nil {
		t.Fatal(err)
	}
	cal, err := sla.DefaultItalianCalendar()
	if err != nil {
		t.Fatal(err)
	}
	svc := &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}
	a := &auth.Service{Pool: pool, Key: auth.SessionKey(strings.Repeat("r", 40)), DemoTenantID: rolesTenant}
	if err := a.EnsureDemoAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	tokens := map[string]string{}
	for _, role := range []string{auth.RoleAdmin, auth.RoleAgent, auth.RoleRequester} {
		s, err := a.DemoLogin(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		tokens[role] = s.AccessToken
	}
	return New(Options{Tickets: svc, Admin: &admin.Service{Pool: pool}, Auth: a}), tokens
}

func do(t *testing.T, h http.Handler, token, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestRolesOnEveryAPI(t *testing.T) {
	h, tok := rolesServer(t)
	admin, agent, req := tok[auth.RoleAdmin], tok[auth.RoleAgent], tok[auth.RoleRequester]

	if code, _ := do(t, h, "", "GET", "/api/v1/tickets", nil); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	if code, _ := do(t, h, "not-a-token", "GET", "/api/v1/tickets", nil); code != 401 {
		t.Fatalf("bad token: %d", code)
	}

	// An agent opens a ticket for someone else, the requester one for herself.
	code, other := do(t, h, agent, "POST", "/api/v1/tickets", map[string]any{"type": "incident", "title": "Stampante ferma al piano 2", "description": "Non stampa", "requester": "Federica Conti"})
	if code != 201 {
		t.Fatalf("agent create: %d %v", code, other)
	}
	code, mine := do(t, h, req, "POST", "/api/v1/tickets", map[string]any{"type": "request", "title": "Nuovo monitor per la postazione", "description": "Mi serve un secondo monitor", "requester": "Qualcun altro", "assignee": "Luca Bassi"})
	if code != 201 || mine["requester"] != "Anna Rossi" || mine["assignee"] != "" {
		t.Fatalf("requester create: %d %v", code, mine)
	}
	mineID, otherID := mine["id"].(string), other["id"].(string)

	if code, _ := do(t, h, agent, "POST", "/api/v1/tickets/"+mineID+"/comments", map[string]any{"kind": "note", "body": "nota interna riservata"}); code != 201 {
		t.Fatalf("agent note: %d", code)
	}

	// Requester: only own tickets, no notes, no agent or admin APIs.
	_, list := do(t, h, req, "GET", "/api/v1/tickets", nil)
	for _, it := range list["items"].([]any) {
		if it.(map[string]any)["requester"] != "Anna Rossi" {
			t.Fatalf("requester sees someone else's ticket: %v", it)
		}
	}
	if code, _ := do(t, h, req, "GET", "/api/v1/tickets/"+otherID, nil); code != 404 {
		t.Fatalf("requester reads other ticket: %d", code)
	}
	_, got := do(t, h, req, "GET", "/api/v1/tickets/"+mineID, nil)
	if b, _ := json.Marshal(got); strings.Contains(string(b), "nota interna") {
		t.Fatalf("requester sees internal note: %s", b)
	}
	for _, c := range []struct{ method, path string }{
		{"PATCH", "/api/v1/tickets/" + mineID}, {"POST", "/api/v1/tickets/" + mineID + "/suggestions"},
		{"POST", "/api/v1/tickets/" + mineID + "/swarm"},
		{"GET", "/api/v1/people"}, {"GET", "/api/v1/admin/settings"}, {"GET", "/api/v1/admin/audit"},
	} {
		if code, _ := do(t, h, req, c.method, c.path, map[string]any{}); code != 403 {
			t.Errorf("requester %s %s: %d, want 403", c.method, c.path, code)
		}
	}
	if code, _ := do(t, h, req, "POST", "/api/v1/tickets", map[string]any{"type": "change", "title": "Cambio firewall"}); code != 403 {
		t.Fatalf("requester opened a change: %d", code)
	}
	if code, _ := do(t, h, req, "POST", "/api/v1/tickets/"+mineID+"/comments", map[string]any{"kind": "note", "body": "x"}); code != 403 {
		t.Fatalf("requester note: %d", code)
	}
	if code, _ := do(t, h, req, "POST", "/api/v1/tickets/"+otherID+"/comments", map[string]any{"kind": "reply", "body": "x"}); code != 404 {
		t.Fatalf("requester replies on other ticket: %d", code)
	}
	if code, _ := do(t, h, req, "POST", "/api/v1/tickets/"+mineID+"/comments", map[string]any{"kind": "reply", "body": "Grazie!"}); code != 201 {
		t.Fatalf("requester reply: %d", code)
	}

	// Agent: tickets yes, console no. Admin: console yes.
	if code, _ := do(t, h, agent, "PATCH", "/api/v1/tickets/"+mineID, map[string]any{"status": "in_progress"}); code != 200 {
		t.Fatalf("agent update: %d", code)
	}
	if code, _ := do(t, h, agent, "GET", "/api/v1/admin/settings", nil); code != 403 {
		t.Fatalf("agent console: %d", code)
	}
	if code, _ := do(t, h, admin, "GET", "/api/v1/admin/settings", nil); code != 200 {
		t.Fatalf("admin console: %d", code)
	}

	// The audit trail names the real person, not a fixed demo user.
	_, audit := do(t, h, admin, "GET", "/api/v1/admin/audit?limit=20", nil)
	b, _ := json.Marshal(audit)
	if !strings.Contains(string(b), `"actor":"Luca Bassi"`) || !strings.Contains(string(b), `"actor":"Anna Rossi"`) {
		t.Fatalf("audit actors: %s", b)
	}
	_, sess := do(t, h, req, "GET", "/api/v1/session", nil)
	if u := sess["user"].(map[string]any); u["role"] != "requester" || u["name"] != "Anna Rossi" {
		t.Fatalf("session: %v", sess)
	}
}
