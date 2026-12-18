package ticket_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func TestCustomFields(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	var ve ticket.ValidationError
	if _, err := svc.SaveCustomField(ctx, tenant, "x", ticket.CustomField{Label: "Reparto", Kind: "select"}); !errors.As(err, &ve) {
		t.Fatalf("a list without choices was accepted: %v", err)
	}
	dept, err := svc.SaveCustomField(ctx, tenant, "x", ticket.CustomField{Label: "Reparto", Kind: "select", Active: true,
		Options: []ticket.Option{{Label: "Vendite"}, {Value: "amm", Label: "Amministrazione"}}})
	if err != nil || dept.Key != "x_reparto" || dept.Options[0].Value != "Vendite" {
		t.Fatalf("field: %+v %v", dept, err)
	}
	asset, err := svc.SaveCustomField(ctx, tenant, "x", ticket.CustomField{Label: "Codice cespite è", Kind: "number", Active: true, TicketTypes: []string{"request"}})
	if err != nil || asset.Key != "x_codice_cespite_e" {
		t.Fatalf("field: %+v %v", asset, err)
	}
	if _, err := svc.SaveCustomField(ctx, tenant, "x", ticket.CustomField{Label: "Reparto", Kind: "text"}); !errors.As(err, &ve) {
		t.Fatalf("the same key twice: %v", err)
	}
	// The forms show the fields of the type, after the ITIL ones.
	wf, err := svc.TenantWorkflow(ctx, tenant, "incident")
	if err != nil {
		t.Fatal(err)
	}
	last := wf.Fields[len(wf.Fields)-1]
	if last.Key != "x_reparto" {
		t.Fatalf("incident fields end with %q", last.Key)
	}
	for _, f := range wf.Fields {
		if f.Key == "x_codice_cespite_e" {
			t.Fatal("a request field shows on incidents")
		}
	}
	if _, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "PC", Fields: map[string]string{"x_reparto": "marketing"}}); !errors.As(err, &ve) {
		t.Fatalf("a value outside the list: %v", err)
	}
	if _, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "PC", Fields: map[string]string{"x_codice_cespite_e": "12"}}); !errors.As(err, &ve) {
		t.Fatalf("a request field on an incident: %v", err)
	}
	tk, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "PC", Fields: map[string]string{"x_reparto": "amm"}})
	if err != nil || tk.Fields["x_reparto"] != "amm" {
		t.Fatalf("create: %+v %v", tk.Fields, err)
	}
	// Switched off, the field leaves the forms; its values can be cleared.
	dept.Active = false
	if _, err := svc.SaveCustomField(ctx, tenant, "x", dept); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, tenant, "x", tk.ID, ticket.UpdateInput{Fields: map[string]string{"x_reparto": "Vendite"}}); !errors.As(err, &ve) {
		t.Fatalf("a switched off field was written: %v", err)
	}
	got, err := svc.Update(ctx, tenant, "x", tk.ID, ticket.UpdateInput{Fields: map[string]string{"x_reparto": ""}})
	if err != nil || got.Fields["x_reparto"] != "" {
		t.Fatalf("clear: %+v %v", got.Fields, err)
	}
	if err := svc.DeleteCustomField(ctx, tenant, "x", asset.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.CustomFields(ctx, tenant); len(list) != 1 {
		t.Fatalf("fields left: %d", len(list))
	}
}

func TestSLAPlanOfTheCompany(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	// A round-the-clock contract with a 60-minute target for P3.
	allDay := sla.Calendar{Location: time.UTC, Workdays: map[time.Weekday]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true}, Start: 0, End: 24 * 60}
	cal, _ := sla.DefaultItalianCalendar()
	svc.Settings = func(context.Context, string) (ticket.Config, error) {
		return ticket.Config{Calendar: cal, Policy: sla.DefaultPolicy(),
			Plans: map[string]ticket.Plan{"rossi srl": {Name: "H24", Calendar: allDay, Policy: sla.Policy{ResolutionMinutes: map[int]int{1: 30, 2: 45, 3: 60, 4: 90}}}}}, nil
	}
	a, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Server giù", Organization: "Rossi Srl"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Server giù", Organization: "Bianchi Spa"})
	if err != nil {
		t.Fatal(err)
	}
	if a.SLAPlan != "H24" || a.SLA.TargetMinutes != 60 {
		t.Fatalf("company on the plan: %q %+v", a.SLAPlan, a.SLA)
	}
	if b.SLAPlan != "" || b.SLA.TargetMinutes == 60 {
		t.Fatalf("company without plan: %q %+v", b.SLAPlan, b.SLA)
	}
}

func TestTicketReport(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	for _, in := range []ticket.CreateInput{
		{Title: "Uno", Organization: "Rossi Srl", Assignee: "Giulia"},
		{Title: "Due", Organization: "Rossi Srl", Assignee: "Giulia", Type: "request"},
		{Title: "Tre", Organization: "Bianchi Spa", Assignee: "Marco"},
	} {
		tk, err := svc.Create(ctx, tenant, "x", in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.AddTime(ctx, tenant, in.Assignee, tk.ID, ticket.TimeInput{Minutes: 30}); err != nil {
			t.Fatal(err)
		}
	}
	today := time.Now().UTC().Format("2006-01-02")
	rows, err := svc.Report(ctx, tenant, ticket.ReportQuery{From: today, To: today, By: "organization"})
	if err != nil || len(rows) != 2 {
		t.Fatalf("report: %+v %v", rows, err)
	}
	if r := rows[0]; r.Group != "Rossi Srl" || r.Opened != 2 || r.Open != 2 || r.Minutes != 60 {
		t.Fatalf("first row: %+v", r)
	}
	if rows, _ := svc.Report(ctx, tenant, ticket.ReportQuery{From: today, To: today, By: "type"}); len(rows) != 2 {
		t.Fatalf("by type: %+v", rows)
	}
	var ve ticket.ValidationError
	if _, err := svc.Report(ctx, tenant, ticket.ReportQuery{From: today, To: today, By: "colour"}); !errors.As(err, &ve) {
		t.Fatalf("an unknown grouping: %v", err)
	}
}

func TestAlarms(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	fire := ticket.Alarm{Key: "web01|disk", Title: "Disco pieno su web01", Severity: "critical", CI: "web01", Source: "Zabbix"}
	first, err := svc.RaiseAlarm(ctx, tenant, fire)
	if err != nil || first.Action != "opened" {
		t.Fatalf("first: %+v %v", first, err)
	}
	tk, _ := svc.Get(ctx, tenant, first.TicketID)
	if tk.Priority != 1 || tk.Channel != "event" || tk.Fields["ci"] != "web01" || tk.Fields["channel"] != "event" {
		t.Fatalf("ticket: prio %d channel %q fields %v", tk.Priority, tk.Channel, tk.Fields)
	}
	again, err := svc.RaiseAlarm(ctx, tenant, fire)
	if err != nil || again.Action != "repeated" || again.TicketID != first.TicketID {
		t.Fatalf("repeat: %+v %v", again, err)
	}
	fire.State = "resolved"
	back, err := svc.RaiseAlarm(ctx, tenant, fire)
	if err != nil || back.Action != "recovered" || back.TicketID != first.TicketID {
		t.Fatalf("recovery: %+v %v", back, err)
	}
	tk, _ = svc.Get(ctx, tenant, first.TicketID)
	if back.Resolved != (tk.Status == "resolved") {
		t.Fatalf("resolved %v but status %q", back.Resolved, tk.Status)
	}
	notes := 0
	for _, c := range tk.Comments {
		if c.Kind == "note" {
			notes++
		}
	}
	if notes < 2 {
		t.Fatalf("notes: %d", notes)
	}
	if res, _ := svc.RaiseAlarm(ctx, tenant, fire); res.Action != "ignored" {
		t.Fatalf("a second recovery: %+v", res)
	}
	// After the ticket is resolved, the problem coming back opens a new one.
	if back.Resolved {
		fire.State = "firing"
		next, err := svc.RaiseAlarm(ctx, tenant, fire)
		if err != nil || next.Action != "opened" || next.TicketID == first.TicketID {
			t.Fatalf("again after resolution: %+v %v", next, err)
		}
	}
}
