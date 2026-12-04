package automation_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func addPeople(t *testing.T, auto *automation.Service, tenant string) {
	t.Helper()
	ctx := context.Background()
	err := db.InTenant(ctx, auto.Pool, tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role, team) VALUES
			($1, 'Giulia Ferri', 'giulia.ferri@example.com', 'admin', 'Service Desk'),
			($1, 'Luca Bassi', 'luca.bassi@example.com', 'agent', 'Service Desk')`, tenant)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func moveTo(t *testing.T, auto *automation.Service, tenant, id, stage string, answers map[string]string, fields map[string]string) ticket.Ticket {
	t.Helper()
	tk, err := auto.Move(context.Background(), tenant, "Luca Bassi", id, ticket.UpdateInput{Stage: &stage, Answers: answers, Fields: fields})
	if err != nil {
		t.Fatalf("move to %s: %v", stage, err)
	}
	return tk
}

func triage(t *testing.T, auto *automation.Service, tenant, id string) {
	t.Helper()
	cat := "Rete e VPN"
	if _, err := auto.Move(context.Background(), tenant, "Luca Bassi", id, ticket.UpdateInput{Take: true, Category: &cat,
		Fields: map[string]string{"impact": "2", "urgency": "2", "group": "Service Desk"}}); err != nil {
		t.Fatal(err)
	}
}

// The incident process of the reference flow, through the engine: the
// agent answers the questions, the actions run on the way.
func TestIncidentProcess(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	addPeople(t, auto, tenant)
	ctx := context.Background()

	inc, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Title: "Server di stampa giù", Requester: "Anna Rossi"})
	if err != nil {
		t.Fatal(err)
	}
	moveTo(t, auto, tenant, inc.ID, "triage", nil, nil)
	if _, err := auto.Move(ctx, tenant, "x", inc.ID, ticket.UpdateInput{Stage: ptr("diagnosis"), Answers: map[string]string{"d_sr": "no"}}); err == nil ||
		!strings.Contains(err.Error(), "completa la fase Triage") {
		t.Fatalf("left an incomplete triage: %v", err)
	}
	triage(t, auto, tenant, inc.ID)
	got := moveTo(t, auto, tenant, inc.ID, "diagnosis", map[string]string{"d_sr": "no"}, nil)
	if got.Stage != "diagnosis" || got.Priority != 3 {
		t.Fatalf("diagnosis: %s P%d", got.Stage, got.Priority)
	}
	// "More information?" yes: the owner is notified and the SLA pauses.
	got = moveTo(t, auto, tenant, inc.ID, "waiting", map[string]string{"d_func": "no", "d_info": "yes"},
		map[string]string{"symptoms": "Coda bloccata", "infoRequested": "Modello della stampante"})
	if got.Stage != "waiting" || got.Status != "pending" {
		t.Fatalf("waiting: %s %s", got.Stage, got.Status)
	}
	notes, _, _ := auto.Notifications(ctx, tenant, "luca.bassi@example.com")
	if len(notes) != 1 || !strings.Contains(notes[0].Title, "in attesa di informazioni") {
		t.Fatalf("escalation notification: %+v", notes)
	}
	runs, _ := auto.Runs(ctx, tenant, "", inc.ID, 10)
	if len(runs) != 3 || runs[0].Automation != "Processo Incident" || runs[0].Status != "done" || len(runs[0].Log) != 5 {
		t.Fatalf("runs: %+v", runs)
	}

	// "Is it a service request?" yes: the incident becomes a request and
	// starts the request process.
	other, _ := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Title: "Mi serve un monitor", Requester: "Anna Rossi"})
	moveTo(t, auto, tenant, other.ID, "triage", nil, nil)
	triage(t, auto, tenant, other.ID)
	conv := moveTo(t, auto, tenant, other.ID, "to_request", map[string]string{"d_sr": "yes"}, nil)
	if conv.Type != "request" || !strings.HasPrefix(conv.Key, "REQ-") || conv.Stage != "new" {
		t.Fatalf("converted: %s %s %s", conv.Type, conv.Key, conv.Stage)
	}

	// Impact and urgency high: the major incident procedure, decided by
	// the system, warns the administrator.
	major, _ := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Title: "Gestionale fermo", Requester: "Anna Rossi"})
	moveTo(t, auto, tenant, major.ID, "triage", nil, nil)
	cat := "Applicazioni"
	if _, err := auto.Move(ctx, tenant, "Luca Bassi", major.ID, ticket.UpdateInput{Take: true, Category: &cat,
		Fields: map[string]string{"impact": "1", "urgency": "1", "group": "Service Desk"}}); err != nil {
		t.Fatal(err)
	}
	var ve ticket.ValidationError
	if _, err := auto.Move(ctx, tenant, "x", major.ID, ticket.UpdateInput{Stage: ptr("diagnosis"), Answers: map[string]string{"d_sr": "no"}}); !errors.As(err, &ve) {
		t.Fatalf("a major incident skipped its procedure: %v", err)
	}
	got = moveTo(t, auto, tenant, major.ID, "major", map[string]string{"d_sr": "no"}, nil)
	if got.Priority != 1 || got.Stage != "major" {
		t.Fatalf("major: P%d %s", got.Priority, got.Stage)
	}
	if notes, _, _ := auto.Notifications(ctx, tenant, "giulia.ferri@example.com"); len(notes) != 1 || !strings.Contains(notes[0].Title, "Major incident") {
		t.Fatalf("major notification: %+v", notes)
	}
}

// A catalog request that needs approval goes to the manager by itself,
// pauses the SLA and continues on the answer.
func TestRequestApprovalProcess(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	addPeople(t, auto, tenant)
	mailer := &fakeMail{}
	auto.Mailer = mailer
	ctx := context.Background()

	tk, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Portatile nuovo", Requester: "Anna Rossi",
		Fields: map[string]string{"catalogItem": "hardware", "justification": "Nuova assunzione"}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, tk.ID)
	if got.Stage != "approval" || got.Status != "pending" || got.Fields["approvalRequired"] != "yes" {
		t.Fatalf("request: %s %s %v", got.Stage, got.Status, got.Fields)
	}
	if _, err := auto.Move(ctx, tenant, "x", tk.ID, ticket.UpdateInput{Stage: ptr("triage")}); err == nil {
		t.Fatal("moved a ticket waiting for approval")
	}
	list, _ := auto.Approvals(ctx, tenant, "giulia.ferri@example.com")
	if len(list) != 1 || list[0].Automation != "Processo Service request" {
		t.Fatalf("approvals: %+v", list)
	}
	if _, err := auto.DecideAsUser(ctx, tenant, list[0].ID, "giulia.ferri@example.com", "Giulia Ferri", automation.Decision{Approve: true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, tenant, tk.ID); got.Stage != "triage" {
		t.Fatalf("after approval: %s", got.Stage)
	}

	// A password reset needs no approval: straight to triage.
	pw, _ := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Reset password", Requester: "Anna Rossi",
		Fields: map[string]string{"catalogItem": "password"}})
	if got, _ := svc.Get(ctx, tenant, pw.ID); got.Stage != "triage" {
		t.Fatalf("password reset at %s", got.Stage)
	}
	// A request opened without a catalog item moves on as soon as the
	// service desk picks one.
	open, _ := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: "request", Title: "Accesso alla cartella", Requester: "Anna Rossi"})
	got, err = auto.Move(ctx, tenant, "Luca Bassi", open.ID, ticket.UpdateInput{Fields: map[string]string{"catalogItem": "access"}})
	if err != nil || got.Stage != "approval" {
		t.Fatalf("after picking the item: %s %v", got.Stage, err)
	}
	// Rejected: the requester gets the reason and the request closes.
	list, _ = auto.Approvals(ctx, tenant, "giulia.ferri@example.com")
	if _, err := auto.DecideAsUser(ctx, tenant, list[0].ID, "giulia.ferri@example.com", "Giulia Ferri", automation.Decision{Approve: false, Comment: "Serve il responsabile"}); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(ctx, tenant, open.ID)
	if got.Stage != "rejected" || got.Status != "closed" {
		t.Fatalf("rejected: %s %s", got.Stage, got.Status)
	}
	last := mailer.sent[len(mailer.sent)-1]
	if !strings.HasPrefix(last, "anna.rossi@example.com|") || !strings.Contains(last, "Motivo: Serve il responsabile") {
		t.Fatalf("rejection email: %q", last)
	}
}

// Change: a standard change is pre-approved; a problem opens its change.
func TestChangeAndProblemProcess(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	addPeople(t, auto, tenant)
	ctx := context.Background()

	std, _ := svc.Create(ctx, tenant, "Luca Bassi", ticket.CreateInput{Type: "change", Title: "Rinnovo certificato",
		Fields: map[string]string{"changeType": "standard", "reason": "Scadenza"}})
	var ve ticket.ValidationError
	if _, err := auto.Move(ctx, tenant, "x", std.ID, ticket.UpdateInput{Stage: ptr("scheduled")}); !errors.As(err, &ve) || !strings.Contains(ve.Msg, "Inizio finestra") {
		t.Fatalf("scheduled without a window: %v", err)
	}
	got := moveTo(t, auto, tenant, std.ID, "scheduled", nil, map[string]string{"plannedStart": "2026-12-10T20:00", "plannedEnd": "2026-12-10T21:00"})
	if got.Stage != "scheduled" {
		t.Fatalf("standard change at %s", got.Stage)
	}

	prb, _ := svc.Create(ctx, tenant, "Luca Bassi", ticket.CreateInput{Type: "problem", Title: "Timeout del gestionale", Fields: map[string]string{"source": "reactive"}})
	moveTo(t, auto, tenant, prb.ID, "triage", nil, nil)
	triage(t, auto, tenant, prb.ID)
	moveTo(t, auto, tenant, prb.ID, "analysis", nil, nil)
	got = moveTo(t, auto, tenant, prb.ID, "known_error", map[string]string{"d_wa": "yes"},
		map[string]string{"rcaMethod": "5why", "rootCause": "max_connections ridotto", "workaround": "Riavvio del pool"})
	if got.Fields["knownError"] != "yes" {
		t.Fatalf("known error not recorded: %v", got.Fields)
	}
	got = moveTo(t, auto, tenant, prb.ID, "awaiting_change", map[string]string{"d_chg": "yes"}, nil)
	code := got.Fields["change"]
	if !strings.HasPrefix(code, "CHG-") || got.Status != "pending" {
		t.Fatalf("linked change %q, status %s", code, got.Status)
	}
	page, _ := svc.Search(ctx, tenant, ticket.Query{View: "all", Q: strings.ToLower(code)})
	if page.Total != 1 || page.Items[0].Fields["problem"] != prb.Key || page.Items[0].Fields["origin"] != prb.Key {
		t.Fatalf("change opened by the problem: %+v", page.Items)
	}
}

func ptr[T any](v T) *T { return &v }
