package ticket

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// TimeEntry is time worked on a ticket by one person.
type TimeEntry struct {
	ID        string    `json:"id"`
	TicketID  string    `json:"ticketId"`
	Person    string    `json:"person"`
	Minutes   int       `json:"minutes"`
	Billable  bool      `json:"billable"`
	WorkDate  string    `json:"workDate"` // YYYY-MM-DD
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"createdAt"`
}

// TimeInput records time worked. WorkDate defaults to today.
type TimeInput struct {
	Minutes  int    `json:"minutes"`
	Billable *bool  `json:"billable,omitempty"`
	WorkDate string `json:"workDate,omitempty"`
	Note     string `json:"note,omitempty"`
}

const timeCols = `id, ticket_id, person, minutes, billable, to_char(work_date, 'YYYY-MM-DD'), note, created_at`

func scanTime(r pgx.CollectableRow) (TimeEntry, error) {
	var e TimeEntry
	err := r.Scan(&e.ID, &e.TicketID, &e.Person, &e.Minutes, &e.Billable, &e.WorkDate, &e.Note, &e.CreatedAt)
	return e, err
}

// TimeEntries lists the time worked on a ticket, newest first.
func (s *Service) TimeEntries(ctx context.Context, tenantID, ticketID string) ([]TimeEntry, error) {
	if !looksLikeUUID(ticketID) {
		return nil, ErrNotFound
	}
	var out []TimeEntry
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, ticketID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT `+timeCols+` FROM time_entries WHERE ticket_id = $1 ORDER BY work_date DESC, created_at DESC`, ticketID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scanTime)
		return err
	})
	if out == nil {
		out = []TimeEntry{}
	}
	return out, err
}

// AddTime records time worked on a ticket by actor.
func (s *Service) AddTime(ctx context.Context, tenantID, actor, ticketID string, in TimeInput) (TimeEntry, error) {
	if in.Minutes < 1 || in.Minutes > 1440 {
		return TimeEntry{}, ValidationError{"indica da 1 minuto a 24 ore"}
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 500 {
		return TimeEntry{}, ValidationError{"la nota del tempo è troppo lunga (massimo 500 caratteri)"}
	}
	day := s.Now()
	if in.WorkDate != "" {
		d, err := time.Parse("2006-01-02", in.WorkDate)
		if err != nil {
			return TimeEntry{}, ValidationError{"data non valida (usa AAAA-MM-GG)"}
		}
		if d.After(s.Now().AddDate(0, 0, 1)) || d.Before(s.Now().AddDate(-1, 0, 0)) {
			return TimeEntry{}, ValidationError{"la data deve essere nell'ultimo anno e non nel futuro"}
		}
		day = d
	}
	billable := in.Billable == nil || *in.Billable
	if !looksLikeUUID(ticketID) {
		return TimeEntry{}, ErrNotFound
	}
	var e TimeEntry
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		t, err := getTx(ctx, tx, ticketID)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `INSERT INTO time_entries (tenant_id, ticket_id, person, minutes, billable, work_date, note)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+timeCols, tenantID, ticketID, actor, in.Minutes, billable, day.Format("2006-01-02"), in.Note)
		if err != nil {
			return err
		}
		e, err = pgx.CollectExactlyOneRow(rows, scanTime)
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.time_added", "ticket", t.ID, map[string]any{"key": t.Key, "minutes": in.Minutes, "billable": billable})
	})
	return e, err
}

// DeleteTime removes a time entry. Only its author or an administrator
// (admin true) may remove it.
func (s *Service) DeleteTime(ctx context.Context, tenantID, actor, id string, admin bool) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var person, ticketID string
		var minutes int
		err := tx.QueryRow(ctx, `SELECT person, ticket_id, minutes FROM time_entries WHERE id = $1`, id).Scan(&person, &ticketID, &minutes)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if person != actor && !admin {
			return ValidationError{"puoi togliere solo il tempo che hai registrato tu"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM time_entries WHERE id = $1`, id); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.time_removed", "ticket", ticketID, map[string]any{"person": person, "minutes": minutes})
	})
}

// TimeRow is one line of the time report: the time of a ticket worked by
// one person in the period.
type TimeRow struct {
	TicketID     string `json:"ticketId"`
	TicketKey    string `json:"ticketKey"`
	Title        string `json:"title"`
	Organization string `json:"organization"`
	Person       string `json:"person"`
	Minutes      int    `json:"minutes"`
	Billable     int    `json:"billable"`
}

// TimeQuery narrows the report to a period (dates included) and, when
// set, to a company or a person.
type TimeQuery struct {
	From, To     string
	Organization string
	Person       string
}

// TimeReport sums the time worked in a period by ticket and person.
func (s *Service) TimeReport(ctx context.Context, tenantID string, q TimeQuery) ([]TimeRow, error) {
	from, err := time.Parse("2006-01-02", q.From)
	if err != nil {
		return nil, ValidationError{"data di inizio non valida (usa AAAA-MM-GG)"}
	}
	to, err := time.Parse("2006-01-02", q.To)
	if err != nil || to.Before(from) {
		return nil, ValidationError{"data di fine non valida"}
	}
	if to.Sub(from) > 366*24*time.Hour {
		return nil, ValidationError{"il periodo massimo è un anno"}
	}
	out := []TimeRow{}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id, t.type, t.number, t.title, t.organization, e.person,
				sum(e.minutes)::int, coalesce(sum(e.minutes) FILTER (WHERE e.billable), 0)::int
			FROM time_entries e JOIN tickets t ON t.id = e.ticket_id
			WHERE e.work_date BETWEEN $1 AND $2 AND ($3 = '' OR t.organization = $3) AND ($4 = '' OR e.person = $4)
			GROUP BY t.id, t.type, t.number, t.title, t.organization, e.person
			ORDER BY t.organization, t.number, e.person LIMIT 5000`, q.From, q.To, strings.TrimSpace(q.Organization), strings.TrimSpace(q.Person))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r TimeRow
			var typ string
			var n int64
			if err := rows.Scan(&r.TicketID, &typ, &n, &r.Title, &r.Organization, &r.Person, &r.Minutes, &r.Billable); err != nil {
				return err
			}
			r.TicketKey = fmt.Sprintf("%s-%d", typePrefix[typ], n)
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
