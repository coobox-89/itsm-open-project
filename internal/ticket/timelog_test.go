package ticket_test

import (
	"context"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func TestTimeEntriesAndReport(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	a, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Server lento", Organization: "Rossi Srl"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Server lento, ancora", Organization: "Rossi Srl"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTime(ctx, tenant, "Giulia", a.ID, ticket.TimeInput{Minutes: 0}); err == nil {
		t.Fatal("zero minutes accepted")
	}
	no := false
	e, err := svc.AddTime(ctx, tenant, "Giulia", a.ID, ticket.TimeInput{Minutes: 45, Note: "analisi"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTime(ctx, tenant, "Marco", a.ID, ticket.TimeInput{Minutes: 30, Billable: &no}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddTime(ctx, tenant, "Giulia", b.ID, ticket.TimeInput{Minutes: 15}); err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, a.ID)
	if got.TimeSpent != 75 {
		t.Fatalf("time spent = %d", got.TimeSpent)
	}
	// Only the author or an administrator removes an entry.
	if err := svc.DeleteTime(ctx, tenant, "Marco", e.ID, false); err == nil {
		t.Fatal("someone else's time was removed")
	}
	today := time.Now().Format("2006-01-02")
	rows, err := svc.TimeReport(ctx, tenant, ticket.TimeQuery{From: today, To: today, Organization: "Rossi Srl"})
	if err != nil || len(rows) != 3 {
		t.Fatalf("report: %+v %v", rows, err)
	}
	total, billable := 0, 0
	for _, r := range rows {
		total += r.Minutes
		billable += r.Billable
	}
	if total != 90 || billable != 60 {
		t.Fatalf("total %d billable %d", total, billable)
	}
	// Merging carries the time over.
	if _, err := svc.Merge(ctx, tenant, "Giulia", b.ID, a.Key); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(ctx, tenant, a.ID)
	if got.TimeSpent != 90 {
		t.Fatalf("time after merge = %d", got.TimeSpent)
	}
	if err := svc.DeleteTime(ctx, tenant, "Giulia", e.ID, false); err != nil {
		t.Fatal(err)
	}
}
