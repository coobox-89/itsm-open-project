package automation_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func TestValidate(t *testing.T) {
	ok := automation.AssetRequest("Giulia", "giulia@example.com", "").Graph
	if err := ok.Validate(); err != nil {
		t.Fatalf("template invalid: %v", err)
	}
	cases := map[string]func(g *automation.Graph){
		"no trigger": func(g *automation.Graph) { g.Nodes = g.Nodes[1:] },
		"bad approver": func(g *automation.Graph) {
			g.Nodes[2].Data = map[string]string{"approverEmail": "nobody"}
		},
		"edge to missing node": func(g *automation.Graph) {
			g.Edges = append(g.Edges, automation.Edge{ID: "x", Source: "start", Target: "ghost"})
		},
		"approval without branch": func(g *automation.Graph) { g.Edges[2].Handle = "" },
		"loop": func(g *automation.Graph) {
			g.Edges = append(g.Edges, automation.Edge{ID: "x", Source: "mail-ok", Target: "to-approval"})
		},
		"unknown type": func(g *automation.Graph) { g.Nodes[1].Type = "shell" },
	}
	for name, mutate := range cases {
		g := automation.AssetRequest("Giulia", "giulia@example.com", "").Graph
		mutate(&g)
		var ve automation.ValidationError
		if err := g.Validate(); !errors.As(err, &ve) {
			t.Errorf("%s: got %v, want a validation error", name, err)
		}
	}
}

type fakeMail struct {
	mu   sync.Mutex
	sent []string
}

func (f *fakeMail) Send(to, subject, body string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, to+"|"+subject+"|"+body)
	return nil
}

func setup(t *testing.T) (*pgxpool.Pool, *ticket.Service, *automation.Service, string) {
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
	cal, err := sla.DefaultItalianCalendar()
	if err != nil {
		t.Fatal(err)
	}
	svc := &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}
	auto := &automation.Service{Pool: pool, Tickets: svc, PublicURL: "https://alveo.example", Now: time.Now}
	svc.Events = auto.OnTicketEvent

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	tenant := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(ctx, pool, tenant, "test "+tenant[:8]); err != nil {
		t.Fatal(err)
	}
	err = db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role) VALUES ($1, 'Anna Rossi', 'anna.rossi@example.com', 'requester')`, tenant)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return pool, svc, auto, tenant
}

// The ready "richiesta asset aziendale" workflow, end to end: the request
// waits for the manager, the manager answers from the email link or from
// the app, and the flow continues on the branch of the answer.
func TestAssetRequestApproval(t *testing.T) {
	pool, svc, auto, tenant := setup(t)
	ctx := context.Background()
	mailer := &fakeMail{}
	auto.Mailer = mailer

	tpl := automation.AssetRequest("Giulia Ferri", "Giulia.Ferri@example.com", "Postazioni di lavoro")
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: tpl.Name, Enabled: true, Graph: tpl.Graph}); err != nil {
		t.Fatal(err)
	}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: tpl.Name, Graph: tpl.Graph}); err == nil {
		t.Fatal("duplicate name accepted")
	}

	// An incident and a request of another category do not start it.
	if _, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "incident", Title: "PC lento", Requester: "Anna Rossi", Category: "Postazioni di lavoro"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Accesso CRM", Requester: "Anna Rossi", Category: "Applicazioni"}); err != nil {
		t.Fatal(err)
	}
	runs, _ := auto.Runs(ctx, tenant, "", "", 10)
	if len(runs) != 0 {
		t.Fatalf("runs = %d, want 0", len(runs))
	}

	// The asset request waits for the manager.
	tk, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Nuovo laptop", Requester: "Anna Rossi", Category: "Postazioni di lavoro", Description: "Per la nuova collega"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, tk.ID)
	if got.Stage != "approval" {
		t.Fatalf("stage = %q, want approval", got.Stage)
	}
	runs, _ = auto.Runs(ctx, tenant, "", tk.ID, 10)
	if len(runs) != 1 || runs[0].Status != "waiting" {
		t.Fatalf("runs = %+v, want one waiting", runs)
	}
	if len(mailer.sent) != 1 || !strings.HasPrefix(mailer.sent[0], "giulia.ferri@example.com|Approvazione richiesta: "+tk.Key) {
		t.Fatalf("emails = %v", mailer.sent)
	}
	link := mailer.sent[0][strings.Index(mailer.sent[0], "https://alveo.example/#/approvazione/"):]
	token := strings.TrimPrefix(strings.Fields(link)[0], "https://alveo.example/#/approvazione/")

	notes, unread, err := auto.Notifications(ctx, tenant, "GIULIA.FERRI@example.com")
	if err != nil || unread != 1 || len(notes) != 1 {
		t.Fatalf("notifications = %v unread=%d err=%v", notes, unread, err)
	}
	pending, _ := auto.Approvals(ctx, tenant, "giulia.ferri@example.com")
	if len(pending) != 1 || pending[0].Status != "pending" || pending[0].TicketKey != tk.Key {
		t.Fatalf("approvals = %+v", pending)
	}

	// Only the approver may answer, and a wrong link finds nothing.
	if _, err := auto.DecideAsUser(ctx, tenant, pending[0].ID, "luca.bassi@example.com", "Luca", automation.Decision{Approve: true}); !errors.Is(err, automation.ErrNotFound) {
		t.Fatalf("other user decided: %v", err)
	}
	if _, err := auto.ApprovalByToken(ctx, tenant+"."+strings.Repeat("0", 48)); !errors.Is(err, automation.ErrNotFound) {
		t.Fatalf("bad token: %v", err)
	}
	a, err := auto.ApprovalByToken(ctx, token)
	if err != nil || a.TicketTitle != "Nuovo laptop" || a.Description != "Per la nuova collega" {
		t.Fatalf("by token: %+v %v", a, err)
	}

	// Approved from the link: the request moves to fulfillment and the
	// requester is told by email.
	a, err = auto.DecideByToken(ctx, token, automation.Decision{Approve: true, Comment: "Ok, budget disponibile"})
	if err != nil || a.Status != "approved" || a.DecidedBy != "Giulia Ferri" {
		t.Fatalf("decide: %+v %v", a, err)
	}
	if _, err := auto.DecideByToken(ctx, token, automation.Decision{Approve: false}); !errors.Is(err, automation.ErrDecided) {
		t.Fatalf("second answer: %v", err)
	}
	got, _ = svc.Get(ctx, tenant, tk.ID)
	if got.Stage != "triage" {
		t.Fatalf("stage = %q, want triage", got.Stage)
	}
	foundNote := false
	for _, c := range got.Comments {
		foundNote = foundNote || (c.Kind == "note" && strings.Contains(c.Body, "Approvazione approvata da Giulia Ferri") && strings.Contains(c.Body, "budget disponibile"))
	}
	if !foundNote {
		t.Fatalf("no decision note in %+v", got.Comments)
	}
	if len(mailer.sent) != 2 || !strings.HasPrefix(mailer.sent[1], "anna.rossi@example.com|"+tk.Key+" approvata|") {
		t.Fatalf("emails = %v", mailer.sent)
	}
	runs, _ = auto.Runs(ctx, tenant, "", tk.ID, 10)
	if runs[0].Status != "done" || len(runs[0].Log) != 6 {
		t.Fatalf("run = %+v", runs[0])
	}

	// Rejected from the app: the request is closed as rejected and the
	// email carries the reason.
	tk2, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Secondo monitor", Requester: "Anna Rossi", Category: "Postazioni di lavoro"})
	if err != nil {
		t.Fatal(err)
	}
	list, _ := auto.Approvals(ctx, tenant, "giulia.ferri@example.com")
	if list[0].Status != "pending" || list[0].TicketID != tk2.ID {
		t.Fatalf("pending first: %+v", list)
	}
	if _, err := auto.DecideAsUser(ctx, tenant, list[0].ID, "giulia.ferri@example.com", "Giulia Ferri", automation.Decision{Approve: false, Comment: "Già assegnato"}); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(ctx, tenant, tk2.ID)
	if got.Stage != "rejected" || got.Status != "closed" {
		t.Fatalf("stage = %q status = %q", got.Stage, got.Status)
	}
	last := mailer.sent[len(mailer.sent)-1]
	if !strings.Contains(last, "non approvata") || !strings.Contains(last, "Motivo: Già assegnato") {
		t.Fatalf("rejection email = %q", last)
	}
	box, _ := auto.Outbox(ctx, tenant, 10)
	if len(box) != 4 || box[0].Status != "sent" {
		t.Fatalf("outbox = %+v", box)
	}
	if err := auto.MarkRead(ctx, tenant, "giulia.ferri@example.com", ""); err != nil {
		t.Fatal(err)
	}
	if _, unread, _ := auto.Notifications(ctx, tenant, "giulia.ferri@example.com"); unread != 0 {
		t.Fatalf("unread = %d", unread)
	}
	_ = pool
}

// A condition branches, actions change the ticket, and an action that
// cannot run is recorded as a failed step without stopping the change
// that started the workflow.
func TestConditionsAndFailures(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	ctx := context.Background()
	g := automation.Graph{
		Nodes: []automation.Node{
			{ID: "t", Type: automation.Trigger, Data: map[string]string{"event": "created", "ticketType": "incident"}},
			{ID: "c", Type: automation.Condition, Data: map[string]string{"field": "title", "op": "contains", "value": "server"}},
			{ID: "p", Type: automation.SetField, Data: map[string]string{"field": "priority", "value": "1"}},
			{ID: "a", Type: automation.Assign, Data: map[string]string{"assignee": "Marta Colombo"}},
			{ID: "n", Type: automation.Note, Data: map[string]string{"body": "Priorità alzata per {{ticket.key}}"}},
			{ID: "m", Type: automation.Email, Data: map[string]string{"to": "assignee", "subject": "x"}},
			{ID: "o", Type: automation.Notify, Data: map[string]string{"to": "requester", "message": "Ricevuto {{ticket.key}}"}},
		},
		Edges: []automation.Edge{
			{ID: "1", Source: "t", Target: "c"},
			{ID: "2", Source: "c", Handle: "yes", Target: "p"},
			{ID: "3", Source: "p", Target: "a"},
			{ID: "4", Source: "a", Target: "n"},
			{ID: "5", Source: "c", Handle: "no", Target: "m"},
			{ID: "6", Source: "t", Target: "o"},
		},
	}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Server critici", Enabled: true, Graph: g}); err != nil {
		t.Fatal(err)
	}
	hit, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Type: "incident", Title: "Il server di posta è giù", Requester: "Anna Rossi", Priority: 3})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, hit.ID)
	if got.Priority != 1 || got.Assignee != "Marta Colombo" {
		t.Fatalf("priority=%d assignee=%q", got.Priority, got.Assignee)
	}
	runs, _ := auto.Runs(ctx, tenant, "", hit.ID, 10)
	if runs[0].Status != "done" {
		t.Fatalf("run = %+v", runs[0])
	}
	if _, unread, _ := auto.Notifications(ctx, tenant, "anna.rossi@example.com"); unread != 1 {
		t.Fatalf("requester notifications = %d", unread)
	}

	// No assignee to write to: the step fails, the ticket is still created.
	miss, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Type: "incident", Title: "Mouse rotto", Requester: "Anna Rossi"})
	if err != nil {
		t.Fatal(err)
	}
	runs, _ = auto.Runs(ctx, tenant, "", miss.ID, 10)
	if runs[0].Status != "failed" {
		t.Fatalf("run = %+v", runs[0])
	}
	failed := false
	for _, e := range runs[0].Log {
		failed = failed || (!e.OK && strings.Contains(e.Message, "assegnatario"))
	}
	if !failed {
		t.Fatalf("log = %+v", runs[0].Log)
	}
	// Without a mail server nothing leaves the outbox.
	box, _ := auto.Outbox(ctx, tenant, 10)
	for _, e := range box {
		if e.Status != "stored" {
			t.Fatalf("outbox = %+v", box)
		}
	}

	// A disabled workflow does not run; a draft may be incomplete.
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Bozza", Graph: automation.Graph{}}); err != nil {
		t.Fatalf("draft rejected: %v", err)
	}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Rotta", Enabled: true, Graph: automation.Graph{}}); err == nil {
		t.Fatal("invalid enabled workflow accepted")
	}
}

// A workflow that asks an approval the process of the ticket already asked
// follows that answer: one email to the approver, one decision, both go on.
func TestWorkflowFollowsProcessApproval(t *testing.T) {
	pool, svc, auto, tenant := setup(t)
	ctx := context.Background()
	mailer := &fakeMail{}
	auto.Mailer = mailer
	err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role) VALUES ($1, 'Giulia Ferri', 'giulia.ferri@example.com', 'admin')`, tenant)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	tpl := automation.AssetRequest("Giulia Ferri", "giulia.ferri@example.com", "Postazioni di lavoro")
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: tpl.Name, Enabled: true, Graph: tpl.Graph}); err != nil {
		t.Fatal(err)
	}
	tk, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Portatile", Requester: "Anna Rossi",
		Category: "Postazioni di lavoro", Fields: map[string]string{"catalogItem": "hardware"}})
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, m := range mailer.sent {
		if strings.HasPrefix(m, "giulia.ferri@example.com|Approvazione richiesta") {
			asked++
		}
	}
	if asked != 1 {
		t.Fatalf("approval emails = %d, want 1: %v", asked, mailer.sent)
	}
	pending, _ := auto.Approvals(ctx, tenant, "giulia.ferri@example.com")
	if len(pending) != 1 {
		t.Fatalf("approvals to answer = %d, want 1", len(pending))
	}
	if _, err := auto.DecideAsUser(ctx, tenant, pending[0].ID, "giulia.ferri@example.com", "Giulia Ferri", automation.Decision{Approve: true}); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, tk.ID)
	if got.Stage != "triage" {
		t.Fatalf("stage = %q, want triage", got.Stage)
	}
	runs, _ := auto.Runs(ctx, tenant, "", tk.ID, 10)
	for _, r := range runs {
		if r.Status == "waiting" {
			t.Fatalf("run still waiting: %+v", r)
		}
	}
	outcome := 0
	for _, m := range mailer.sent {
		if strings.HasPrefix(m, "anna.rossi@example.com|"+tk.Key+" approvata|") {
			outcome++
		}
	}
	if outcome != 1 {
		t.Fatalf("outcome emails = %d, want 1: %v", outcome, mailer.sent)
	}
}

// A workflow started by inactivity runs once per period of silence of an
// open ticket in the stage it watches.
func TestIdleWorkflow(t *testing.T) {
	pool, svc, auto, tenant := setup(t)
	ctx := context.Background()
	g := automation.Graph{
		Nodes: []automation.Node{
			{ID: "t", Type: automation.Trigger, Data: map[string]string{"event": automation.EventIdle, "ticketType": "incident"}},
			{ID: "n", Type: automation.Notify, Data: map[string]string{"to": "requester", "message": "Ci sei? {{ticket.key}}"}},
		},
		Edges: []automation.Edge{{ID: "1", Source: "t", Target: "n"}},
	}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Promemoria", Enabled: true, Graph: g}); err == nil {
		t.Fatal("an idle trigger without hours was accepted")
	}
	g.Nodes[0].Data["hours"] = "48"
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Promemoria", Enabled: true, Graph: g}); err != nil {
		t.Fatal(err)
	}
	old, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Type: "incident", Title: "Fermo da giorni", Requester: "Anna Rossi"})
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Type: "incident", Title: "Appena aperto", Requester: "Anna Rossi"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = now() - interval '3 days' WHERE id = $1`, old.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := auto.RunIdle(ctx, tenant); err != nil || n != 1 {
		t.Fatalf("idle runs = %d %v", n, err)
	}
	// Still silent, but already reminded: nothing new until the next change.
	if n, err := auto.RunIdle(ctx, tenant); err != nil || n != 0 {
		t.Fatalf("second pass = %d %v", n, err)
	}
	runs, _ := auto.Runs(ctx, tenant, "", old.ID, 10)
	if len(runs) != 1 || runs[0].Status != "done" {
		t.Fatalf("runs of the silent ticket: %+v", runs)
	}
	if runs, _ := auto.Runs(ctx, tenant, "", fresh.ID, 10); len(runs) != 0 {
		t.Fatalf("a fresh ticket was reminded: %+v", runs)
	}
}
