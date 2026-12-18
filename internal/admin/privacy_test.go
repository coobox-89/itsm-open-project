package admin_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/db"
)

func TestForgetExportAndRetention(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	var personID, keepID, oldID string
	err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO people (tenant_id, name, email, role) VALUES ($1, 'Lucia Verdi', 'lucia@verdi.it', 'requester') RETURNING id`, tenant).Scan(&personID); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO tickets (tenant_id, type, title, description, requester, category, priority, status, stage)
			VALUES ($1, 'incident', 'PC di Lucia Verdi', 'Scrive lucia@verdi.it: non parte', 'Lucia Verdi', 'Hardware', 3, 'new', 'new') RETURNING id`, tenant).Scan(&keepID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, kind, author, body) VALUES ($1, $2, 'reply', 'Lucia Verdi', 'Grazie, Lucia Verdi')`, tenant, keepID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO outbound_emails (tenant_id, recipient, subject, body, status, created_at) VALUES ($1, 'lucia@verdi.it', 'Ricevuto', 'Ciao Lucia', 'sent', now() - interval '400 days')`, tenant); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO tickets (tenant_id, type, title, requester, category, priority, status, stage, updated_at)
			VALUES ($1, 'incident', 'Vecchio', 'Altro', 'Hardware', 3, 'closed', 'closed', now() - interval '400 days') RETURNING id`, tenant).Scan(&oldID)
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := svc.ExportPerson(ctx, tenant, "admin", personID)
	if err != nil || len(data.Tickets) != 1 || len(data.Messages) != 1 || len(data.Emails) != 1 {
		t.Fatalf("export: %+v %v", data, err)
	}

	f, err := svc.ForgetPerson(ctx, tenant, "admin", personID)
	if err != nil || f.Tickets != 1 || f.Messages != 1 || f.Emails != 1 || !strings.HasPrefix(f.Label, "Persona rimossa ") {
		t.Fatalf("forget: %+v %v", f, err)
	}
	var requester, title, desc, author, body, recipient string
	err = db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT requester, title, description FROM tickets WHERE id = $1`, keepID).Scan(&requester, &title, &desc); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT author, body FROM ticket_comments WHERE ticket_id = $1`, keepID).Scan(&author, &body); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT recipient FROM outbound_emails LIMIT 1`).Scan(&recipient)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{requester, title, desc, author, body, recipient} {
		if strings.Contains(v, "Lucia Verdi") || strings.Contains(v, "lucia@verdi.it") {
			t.Fatalf("the person is still there: %q", v)
		}
	}
	if _, err := svc.Person(ctx, tenant, personID); err == nil {
		t.Fatal("the directory entry is still there")
	}

	// Retention: zero keeps everything, then old closed tickets and mail go.
	if p, err := svc.ApplyRetention(ctx, tenant, time.Now()); err != nil || p.Tickets+p.Emails != 0 {
		t.Fatalf("retention off: %+v %v", p, err)
	}
	st, _ := svc.Settings(ctx, tenant)
	st.Retention = admin.Retention{ClosedTickets: 10}
	if _, err := svc.SaveSettings(ctx, tenant, "admin", st); err == nil {
		t.Fatal("a retention under 30 days was accepted")
	}
	st.Retention = admin.Retention{ClosedTickets: 365, MailLog: 365}
	if _, err := svc.SaveSettings(ctx, tenant, "admin", st); err != nil {
		t.Fatal(err)
	}
	p, err := svc.ApplyRetention(ctx, tenant, time.Now())
	if err != nil || p.Tickets != 1 || p.Emails != 1 {
		t.Fatalf("retention: %+v %v", p, err)
	}
	var left int
	_ = db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM tickets`).Scan(&left)
	})
	if left != 1 {
		t.Fatalf("tickets left = %d", left)
	}
}
