package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Privacy: what the platform keeps about a person, the right to be
// forgotten (GDPR art. 17) and the deletion of old records.

// PersonData is everything kept about one person, for an access request
// (GDPR art. 15) or to move it elsewhere (art. 20).
type PersonData struct {
	ExportedAt  time.Time        `json:"exportedAt"`
	Person      Person           `json:"person"`
	Tickets     []map[string]any `json:"tickets"`
	Messages    []map[string]any `json:"messages"`
	TimeEntries []map[string]any `json:"timeEntries"`
	Emails      []map[string]any `json:"emails"`
}

func collect(ctx context.Context, tx pgx.Tx, sql string, args ...any) ([]map[string]any, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToMap)
	if out == nil {
		out = []map[string]any{}
	}
	return out, err
}

// ExportPerson gathers the records of a person of the directory.
func (s *Service) ExportPerson(ctx context.Context, tenantID, actor, id string) (PersonData, error) {
	p, err := s.Person(ctx, tenantID, id)
	if err != nil {
		return PersonData{}, err
	}
	out := PersonData{ExportedAt: time.Now().UTC(), Person: p}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		who := `(requester = $1 OR lower(requester) = lower($2) OR assignee = $1)`
		if out.Tickets, err = collect(ctx, tx, `SELECT id, type, number, title, description, requester, assignee, organization, status, created_at, updated_at
			FROM tickets WHERE `+who+` ORDER BY created_at`, p.Name, p.Email); err != nil {
			return err
		}
		if out.Messages, err = collect(ctx, tx, `SELECT c.ticket_id, c.kind, c.author, c.body, c.created_at FROM ticket_comments c
			WHERE c.author = $1 OR (c.kind = 'reply' AND c.ticket_id IN (SELECT id FROM tickets WHERE requester = $1 OR lower(requester) = lower($2)))
			ORDER BY c.created_at`, p.Name, p.Email); err != nil {
			return err
		}
		if out.TimeEntries, err = collect(ctx, tx, `SELECT ticket_id, minutes, billable, work_date, note FROM time_entries WHERE person = $1 ORDER BY work_date`, p.Name); err != nil {
			return err
		}
		if out.Emails, err = collect(ctx, tx, `SELECT 'sent' AS direction, recipient AS address, subject, created_at FROM outbound_emails WHERE lower(recipient) = lower($1)
			UNION ALL SELECT 'received', sender, subject, received_at FROM inbound_emails WHERE lower(sender) = lower($1)
			ORDER BY 4`, p.Email); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "person.exported", "person", id, map[string]any{"name": p.Name})
	})
	return out, err
}

// Forgotten tells what the erasure of a person changed.
type Forgotten struct {
	Label    string `json:"label"`
	Tickets  int64  `json:"tickets"`
	Messages int64  `json:"messages"`
	Emails   int64  `json:"emails"`
}

// ForgetPerson erases a person: the directory entry goes, and their name
// and email are replaced by a neutral label wherever the records keep
// them (tickets, messages, time, emails, approvals, notifications, the
// texts of tickets and messages). The tickets stay, for the service
// statistics. The audit log keeps only that an erasure took place.
func (s *Service) ForgetPerson(ctx context.Context, tenantID, actor, id string) (Forgotten, error) {
	p, err := s.Person(ctx, tenantID, id)
	if err != nil {
		return Forgotten{}, err
	}
	if p.Name == actor {
		return Forgotten{}, ValidationError{"non puoi cancellare te stesso"}
	}
	sum := sha256.Sum256([]byte(tenantID + "/" + p.ID))
	label := "Persona rimossa " + hex.EncodeToString(sum[:3])
	f := Forgotten{Label: label}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		name, email := p.Name, strings.ToLower(p.Email)
		exec := func(sql string, args ...any) (int64, error) {
			tag, err := tx.Exec(ctx, sql, args...)
			return tag.RowsAffected(), err
		}
		var err error
		if f.Tickets, err = exec(`UPDATE tickets SET
				requester = CASE WHEN requester = $1 OR lower(requester) = $2 THEN $3 ELSE requester END,
				assignee = CASE WHEN assignee = $1 THEN '' ELSE assignee END,
				title = replace(title, $1, $3), description = replace(replace(description, $1, $3), $2, $3)
			WHERE requester = $1 OR lower(requester) = $2 OR assignee = $1 OR description LIKE '%' || $1 || '%' OR lower(description) LIKE '%' || $2 || '%'`,
			name, email, label); err != nil {
			return err
		}
		if f.Messages, err = exec(`UPDATE ticket_comments SET author = CASE WHEN author = $1 THEN $3 ELSE author END,
				body = replace(replace(body, $1, $3), $2, $3)
			WHERE author = $1 OR body LIKE '%' || $1 || '%' OR lower(body) LIKE '%' || $2 || '%'`, name, email, label); err != nil {
			return err
		}
		for _, q := range []string{
			`UPDATE time_entries SET person = $3 WHERE person = $1 AND $2 <> ''`,
			`DELETE FROM ticket_swarm WHERE member = $1 AND $2 <> '' AND $3 <> ''`,
			`DELETE FROM ticket_followers WHERE person = $1 AND $2 <> '' AND $3 <> ''`,
			`DELETE FROM ticket_presence WHERE person = $1 AND $2 <> '' AND $3 <> ''`,
			`UPDATE ticket_checklist SET done_by = $3 WHERE done_by = $1 AND $2 <> ''`,
			`DELETE FROM notifications WHERE lower(recipient) = $2 AND $1 <> '' AND $3 <> ''`,
			`UPDATE approvals SET approver_name = CASE WHEN approver_name = $1 THEN $3 ELSE approver_name END, approver_email = $3 WHERE lower(approver_email) = $2`,
			`UPDATE people SET manager = '' WHERE manager = $1 AND $2 <> '' AND $3 <> ''`,
			`UPDATE assets SET assigned_to = '' WHERE (assigned_to = $1 OR lower(assigned_to) = $2) AND $3 <> ''`,
		} {
			if _, err := exec(q, name, email, label); err != nil {
				return fmt.Errorf("%s: %w", strings.Fields(q)[1], err)
			}
		}
		var n int64
		if f.Emails, err = exec(`UPDATE outbound_emails SET recipient = $2, body = '(rimosso su richiesta dell''interessato)' WHERE lower(recipient) = $1`, email, label); err != nil {
			return err
		}
		if n, err = exec(`UPDATE inbound_emails SET sender = $2 WHERE lower(sender) = $1`, email, label); err != nil {
			return err
		}
		f.Emails += n
		if _, err := exec(`DELETE FROM people WHERE id = $1`, p.ID); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "person.forgotten", "person", p.ID, map[string]any{"label": label, "tickets": f.Tickets, "messages": f.Messages})
	})
	return f, err
}

// Purged tells what the retention removed.
type Purged struct {
	Tickets int64 `json:"tickets"`
	Emails  int64 `json:"emails"`
}

// ApplyRetention deletes the records older than the retention of the
// tenant: closed tickets (a batch at a time) and the email logs.
func (s *Service) ApplyRetention(ctx context.Context, tenantID string, now time.Time) (Purged, error) {
	st, err := s.Settings(ctx, tenantID)
	if err != nil {
		return Purged{}, err
	}
	r := st.Retention
	var out Purged
	if r.ClosedTickets == 0 && r.MailLog == 0 {
		return out, nil
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if r.ClosedTickets > 0 {
			tag, err := tx.Exec(ctx, `DELETE FROM tickets WHERE id IN (SELECT id FROM tickets WHERE status = 'closed' AND updated_at < $1 LIMIT 500)`,
				now.AddDate(0, 0, -r.ClosedTickets))
			if err != nil {
				return err
			}
			out.Tickets = tag.RowsAffected()
		}
		if r.MailLog > 0 {
			before := now.AddDate(0, 0, -r.MailLog)
			for _, q := range []string{
				`DELETE FROM outbound_emails WHERE created_at < $1 AND status <> 'queued'`,
				`DELETE FROM inbound_emails WHERE received_at < $1`,
			} {
				tag, err := tx.Exec(ctx, q, before)
				if err != nil {
					return err
				}
				out.Emails += tag.RowsAffected()
			}
		}
		if out.Tickets+out.Emails == 0 {
			return nil
		}
		return db.Audit(ctx, tx, tenantID, "Conservazione dati", "retention.applied", "tenant", tenantID, out)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return out, err
}

// Record writes an event to the audit log of the tenant, for changes kept
// outside the tenant tables (access, tokens).
func (s *Service) Record(ctx context.Context, tenantID, actor, action, entity, id string) error {
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return db.Audit(ctx, tx, tenantID, actor, action, entity, id, nil)
	})
}
