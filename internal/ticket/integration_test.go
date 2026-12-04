package ticket_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// These tests need a real PostgreSQL. They run only when
// ITSM_TEST_DATABASE_URL is set (CI sets it; locally: make test-integration).
func setup(t *testing.T) (*pgxpool.Pool, *ticket.Service) {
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
	return pool, &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}
}

func newTenant(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(context.Background(), pool, id, "test "+id[:8]); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestTenantIsolation(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a, b := newTenant(t, pool), newTenant(t, pool)

	tk, err := svc.Create(ctx, a, "test", ticket.CreateInput{Type: "incident", Title: "Solo del tenant A"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Get(ctx, b, tk.ID); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("tenant B read tenant A ticket: err=%v", err)
	}
	list, err := svc.List(ctx, b, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("tenant B sees %d tickets, want 0", len(list))
	}
	if _, err := svc.Update(ctx, b, "test", tk.ID, ticket.UpdateInput{Status: ptr("resolved")}); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("tenant B updated tenant A ticket: err=%v", err)
	}

	// Even raw SQL inside tenant B's scope cannot see or write tenant A rows.
	err = db.InTenant(ctx, pool, b, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tickets WHERE id = $1`, tk.ID).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			return fmt.Errorf("raw select saw %d rows", n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = db.InTenant(ctx, pool, b, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO tickets (tenant_id, type, title) VALUES ($1, 'incident', 'x')`, a)
		return err
	})
	if err == nil {
		t.Fatal("tenant B inserted a ticket for tenant A")
	}
}

func TestAuditIsAppendOnly(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a := newTenant(t, pool)
	if _, err := svc.Create(ctx, a, "test", ticket.CreateInput{Type: "request", Title: "Audit"}); err != nil {
		t.Fatal(err)
	}
	err := db.InTenant(ctx, pool, a, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM audit_events`)
		return err
	})
	if err == nil {
		t.Fatal("delete on audit_events succeeded, want permission error")
	}
}

func TestSuggestDecideAndSurvey(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a := newTenant(t, pool)
	tk, err := svc.Create(ctx, a, "test", ticket.CreateInput{Type: "incident", Title: "VPN giù", Description: "Tutti i colleghi non accedono alla VPN"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Suggest(ctx, a, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Suggestion.Category != "Rete e VPN" || res.Suggestion.Priority != 2 {
		t.Fatalf("suggestion = %+v", res.Suggestion)
	}
	if err := svc.Decide(ctx, a, "test", res.InteractionID, "accepted"); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, a, tk.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Priority != 2 || got.Category != "Rete e VPN" {
		t.Fatalf("accepted suggestion not applied: %+v", got)
	}
	setStatus(t, svc, a, tk.ID, "resolved")
	got, err = svc.SubmitSurvey(ctx, a, tk.ID, ticket.Survey{CSAT: ptr(5), CES: ptr(1)})
	if err != nil {
		t.Fatal(err)
	}
	if got.SLA.State != sla.StateMet || got.XLA.Score == nil {
		t.Fatalf("sla=%v xla=%+v", got.SLA.State, got.XLA)
	}
}

func ptr[T any](v T) *T { return &v }

func TestCommentsSurviveStatusChange(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a := newTenant(t, pool)

	tk, err := svc.Create(ctx, a, "test", ticket.CreateInput{Type: "incident", Title: "Risposta e poi cambio stato"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddComment(ctx, a, "agente", tk.ID, ticket.CommentInput{Kind: "reply", Body: "Ci stiamo lavorando."}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, a, tk.ID); got.Fields["acknowledgedBy"] != "agente" || got.Assignee != "agente" {
		t.Fatalf("the first reply does not take charge: %+v %q", got.Fields, got.Assignee)
	}
	for _, st := range []string{"pending", "resolved"} {
		setStatus(t, svc, a, tk.ID, st)
		got, err := svc.Get(ctx, a, tk.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Comments) != 1 || got.Comments[0].Body != "Ci stiamo lavorando." {
			t.Fatalf("after status %s: comments = %+v", st, got.Comments)
		}
	}
}
