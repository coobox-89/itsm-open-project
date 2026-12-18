package desk_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/desk"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func setup(t *testing.T) (*desk.Service, string) {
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
	cal, _ := sla.DefaultItalianCalendar()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	tenant := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(ctx, pool, tenant, "desk "+tenant[:8]); err != nil {
		t.Fatal(err)
	}
	tickets := &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}
	return &desk.Service{Pool: pool, Tickets: tickets}, tenant
}

func TestResponsesAndSignatures(t *testing.T) {
	svc, tenant := setup(t)
	ctx := context.Background()
	if _, err := svc.SaveResponse(ctx, tenant, "admin", desk.Response{Name: "Saluto", Keyword: "ciao ciao", Body: "Buongiorno {{requester.name}}", Active: true}); err == nil {
		t.Fatal("a keyword with a space was accepted")
	}
	r, err := svc.SaveResponse(ctx, tenant, "admin", desk.Response{Name: "Saluto", Keyword: "::Ciao", Body: "Buongiorno {{requester.name}}", Active: true})
	if err != nil || r.Keyword != "ciao" {
		t.Fatalf("response: %+v %v", r, err)
	}
	if _, err := svc.SaveResponse(ctx, tenant, "admin", desk.Response{Name: "Vecchia", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.Responses(ctx, tenant, true); len(list) != 1 {
		t.Fatalf("active responses: %d", len(list))
	}

	if err := db.InTenant(ctx, svc.Pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role, team) VALUES ($1, 'Giulia', 'giulia@msp.it', 'agent', 'Rete')`, tenant)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveSignature(ctx, tenant, "admin", desk.Signature{Body: "Il service desk"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveSignature(ctx, tenant, "admin", desk.Signature{Team: "Rete", Body: "{{agent.name}} · team {{agent.team}}"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.SignatureFor(ctx, tenant, "Giulia", "giulia@msp.it"); got != "Giulia · team Rete" {
		t.Fatalf("team signature %q", got)
	}
	if got, _ := svc.SignatureFor(ctx, tenant, "Altro", "altro@msp.it"); got != "Il service desk" {
		t.Fatalf("general signature %q", got)
	}
}

func TestApplyMacro(t *testing.T) {
	svc, tenant := setup(t)
	ctx := context.Background()
	tk, err := svc.Tickets.Create(ctx, tenant, "Luca", ticket.CreateInput{Title: "Password scaduta", Requester: "Luca Verdi", Tags: []string{"da-vedere"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveMacro(ctx, tenant, "admin", desk.Macro{Name: "Vuota", Active: true}); err == nil {
		t.Fatal("a macro without actions was accepted")
	}
	m, err := svc.SaveMacro(ctx, tenant, "admin", desk.Macro{Name: "Reset password", Active: true, Actions: desk.MacroActions{
		Priority: 3, Category: "Account", Assignee: "me", AddTags: []string{"password"}, RemoveTags: []string{"da-vedere"},
		Reply: "Ciao {{requester.name}}, ho reimpostato la password di {{ticket.key}}.", Note: "Reset fatto da {{agent.name}}",
	}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := svc.ApplyMacro(ctx, tenant, "Giulia", m.ID, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Assignee != "Giulia" || got.Category != "Account" || len(got.Tags) != 1 || got.Tags[0] != "password" {
		t.Fatalf("macro changes: assignee %q category %q tags %v", got.Assignee, got.Category, got.Tags)
	}
	if len(got.Comments) != 2 || got.Comments[0].Body != "Ciao Luca, ho reimpostato la password di "+tk.Key+"." || got.Comments[1].Kind != "note" {
		t.Fatalf("macro messages: %+v", got.Comments)
	}
	// The first reply took charge of the ticket, as an agent's would.
	if got.Fields["acknowledgedBy"] != "Giulia" {
		t.Fatalf("not taken in charge: %v", got.Fields)
	}
}
