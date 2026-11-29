// Package ticket implements the ticket domain: storage, status changes and
// the SLA/XLA views computed from them.
package ticket

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

// ErrNotFound is returned when a ticket does not exist in the current tenant.
var ErrNotFound = errors.New("ticket not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Statuses that are valid for a ticket. "pending" pauses the SLA clock.
var validStatus = map[string]bool{"new": true, "in_progress": true, "pending": true, "resolved": true, "closed": true}

// Ticket is the API representation, with computed SLA and XLA.
type Ticket struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Type        string        `json:"type"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Requester   string        `json:"requester"`
	Category    string        `json:"category"`
	Priority    int           `json:"priority"`
	Status      string        `json:"status"`
	Assignee    string        `json:"assignee"`
	Reopened    int           `json:"reopened"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
	ResolvedAt  *time.Time    `json:"resolvedAt,omitempty"`
	SLA         sla.Status    `json:"sla"`
	XLA         xla.Result    `json:"xla"`
	Survey      *Survey       `json:"survey,omitempty"`
	History     []StatusEvent `json:"history"`
	Comments    []Comment     `json:"comments,omitempty"`

	sentiment *float64
}

// Survey is the experience feedback left by the requester.
type Survey struct {
	CSAT    *int   `json:"csat,omitempty"`
	CES     *int   `json:"ces,omitempty"`
	Comment string `json:"comment"`
}

// StatusEvent is one step of the ticket's status history.
type StatusEvent struct {
	Status string    `json:"status"`
	At     time.Time `json:"at"`
}

// Config is the tenant configuration used to compute SLA and XLA.
type Config struct {
	Calendar   sla.Calendar
	Policy     sla.Policy
	Weights    xla.Weights
	Thresholds xla.Thresholds
}

// Service is the ticket application service.
type Service struct {
	Pool     *pgxpool.Pool
	Calendar sla.Calendar
	Policy   sla.Policy
	AI       *ai.Gateway
	Now      func() time.Time
	// Settings, when set, returns the tenant's own configuration; otherwise
	// Calendar, Policy and the default XLA weights are used.
	Settings func(ctx context.Context, tenantID string) (Config, error)
	// Provider, when set, returns the AI provider the tenant connected with
	// its own key; nil falls back to the installation default in AI.
	Provider func(ctx context.Context, tenantID string) (ai.Provider, error)
}

func (s *Service) config(ctx context.Context, tenantID string) (Config, error) {
	if s.Settings != nil {
		return s.Settings(ctx, tenantID)
	}
	return Config{Calendar: s.Calendar, Policy: s.Policy, Weights: xla.DefaultWeights(), Thresholds: xla.DefaultThresholds()}, nil
}

// CreateInput is the payload to open a ticket.
type CreateInput struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Requester   string `json:"requester"`
	Category    string `json:"category"`
	Priority    int    `json:"priority"`
	Assignee    string `json:"assignee"`
}

func (in *CreateInput) normalize() error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 300 {
		return ValidationError{"il titolo è obbligatorio (massimo 300 caratteri)"}
	}
	if in.Type == "" {
		in.Type = "incident"
	}
	if in.Type != "incident" && in.Type != "request" {
		return ValidationError{"tipo non valido: usa incident o request"}
	}
	if in.Priority == 0 {
		in.Priority = 3
	}
	if in.Priority < 1 || in.Priority > 4 {
		return ValidationError{"la priorità va da 1 a 4"}
	}
	if in.Category == "" {
		in.Category = "Altro"
	}
	return nil
}

const columns = `id, number, type, title, description, requester, category, priority, status, assignee,
	reopened, sentiment, created_at, updated_at, resolved_at`

func scan(row pgx.Row) (Ticket, error) {
	var t Ticket
	var number int64
	var sentiment *float32
	err := row.Scan(&t.ID, &number, &t.Type, &t.Title, &t.Description, &t.Requester, &t.Category,
		&t.Priority, &t.Status, &t.Assignee, &t.Reopened, &sentiment, &t.CreatedAt, &t.UpdatedAt, &t.ResolvedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	prefix := "INC"
	if t.Type == "request" {
		prefix = "REQ"
	}
	t.Key = fmt.Sprintf("%s-%d", prefix, number)
	if sentiment != nil {
		v := float64(*sentiment)
		t.sentiment = &v
	}
	return t, err
}

// Create opens a ticket and records its first status.
func (s *Service) Create(ctx context.Context, tenantID, actor string, in CreateInput) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	if err := in.normalize(); err != nil {
		return Ticket{}, err
	}
	var t Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		t, err = scan(tx.QueryRow(ctx, `INSERT INTO tickets (tenant_id, type, title, description, requester, category, priority, assignee, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9) RETURNING `+columns,
			tenantID, in.Type, in.Title, in.Description, in.Requester, in.Category, in.Priority, strings.TrimSpace(in.Assignee), s.Now()))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, at) VALUES ($1, $2, 'new', $3)`,
			tenantID, t.ID, t.CreatedAt); err != nil {
			return err
		}
		t.History = []StatusEvent{{"new", t.CreatedAt}}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.created", "ticket", t.ID, map[string]any{"title": t.Title, "priority": t.Priority})
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	return t, nil
}

// List returns the most recent tickets of the tenant.
func (s *Service) List(ctx context.Context, tenantID string, limit int) ([]Ticket, error) {
	return s.list(ctx, tenantID, limit, nil)
}

// ListByRequester returns the most recent tickets opened by one person,
// matched case-insensitively on any of the given names or addresses.
func (s *Service) ListByRequester(ctx context.Context, tenantID string, limit int, who ...string) ([]Ticket, error) {
	keys := []string{}
	for _, w := range who {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			keys = append(keys, w)
		}
	}
	if len(keys) == 0 {
		return []Ticket{}, nil
	}
	return s.list(ctx, tenantID, limit, keys)
}

func (s *Service) list(ctx context.Context, tenantID string, limit int, requesters []string) ([]Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	var out []Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+columns+` FROM tickets
			WHERE $2::text[] IS NULL OR lower(trim(requester)) = ANY($2) ORDER BY created_at DESC LIMIT $1`, limit, requesters)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scan(rows)
			if err != nil {
				return err
			}
			out = append(out, t)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return s.loadDetails(ctx, tx, out)
	})
	if err != nil {
		return nil, err
	}
	for i := range out {
		s.decorate(&out[i], cfg)
	}
	return out, nil
}

// Get returns one ticket.
func (s *Service) Get(ctx context.Context, tenantID, id string) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	var t Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		t, err = getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		list := []Ticket{t}
		if err := s.loadDetails(ctx, tx, list); err != nil {
			return err
		}
		t = list[0]
		return loadComments(ctx, tx, &t)
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	return t, nil
}

func getTx(ctx context.Context, tx pgx.Tx, id string) (Ticket, error) {
	if !looksLikeUUID(id) {
		return Ticket{}, ErrNotFound
	}
	return scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM tickets WHERE id = $1`, id))
}

// UpdateInput changes status, priority or category.
type UpdateInput struct {
	Status   *string `json:"status"`
	Priority *int    `json:"priority"`
	Category *string `json:"category"`
	Assignee *string `json:"assignee"`
}

// Update applies changes and records status transitions.
func (s *Service) Update(ctx context.Context, tenantID, actor, id string, in UpdateInput) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	if in.Status != nil && !validStatus[*in.Status] {
		return Ticket{}, ValidationError{"stato non valido"}
	}
	if in.Priority != nil && (*in.Priority < 1 || *in.Priority > 4) {
		return Ticket{}, ValidationError{"la priorità va da 1 a 4"}
	}
	var t Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		now := s.Now()
		changes := map[string]any{}
		if in.Priority != nil && *in.Priority != cur.Priority {
			changes["priority"] = *in.Priority
		}
		if in.Category != nil && *in.Category != cur.Category {
			changes["category"] = *in.Category
		}
		if in.Assignee != nil && strings.TrimSpace(*in.Assignee) != cur.Assignee {
			changes["assignee"] = strings.TrimSpace(*in.Assignee)
		}
		if in.Status != nil && *in.Status != cur.Status {
			changes["status"] = *in.Status
			reopen := (cur.Status == "resolved" || cur.Status == "closed") && (*in.Status != "resolved" && *in.Status != "closed")
			if _, err := tx.Exec(ctx, `UPDATE tickets SET status = $2,
				resolved_at = CASE WHEN $2 IN ('resolved', 'closed') THEN coalesce(resolved_at, $3) ELSE NULL END,
				reopened = reopened + CASE WHEN $4 THEN 1 ELSE 0 END
				WHERE id = $1`, id, *in.Status, now, reopen); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, at) VALUES ($1, $2, $3, $4)`,
				tenantID, id, *in.Status, now); err != nil {
				return err
			}
		}
		if p, ok := changes["priority"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET priority = $2 WHERE id = $1`, id, p); err != nil {
				return err
			}
		}
		if a, ok := changes["assignee"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET assignee = $2 WHERE id = $1`, id, a); err != nil {
				return err
			}
		}
		if c, ok := changes["category"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET category = $2 WHERE id = $1`, id, c); err != nil {
				return err
			}
		}
		if len(changes) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, id, now); err != nil {
				return err
			}
			if err := db.Audit(ctx, tx, tenantID, actor, "ticket.updated", "ticket", id, changes); err != nil {
				return err
			}
		}
		t, err = getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		list := []Ticket{t}
		if err := s.loadDetails(ctx, tx, list); err != nil {
			return err
		}
		t = list[0]
		// Replies and notes stay part of the ticket's record after every change.
		return loadComments(ctx, tx, &t)
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	return t, nil
}

// SubmitSurvey stores CSAT/CES feedback for a resolved ticket.
func (s *Service) SubmitSurvey(ctx context.Context, tenantID, id string, in Survey) (Ticket, error) {
	if in.CSAT == nil && in.CES == nil {
		return Ticket{}, ValidationError{"indica almeno CSAT o CES"}
	}
	if in.CSAT != nil && (*in.CSAT < 1 || *in.CSAT > 5) {
		return Ticket{}, ValidationError{"CSAT va da 1 a 5"}
	}
	if in.CES != nil && (*in.CES < 1 || *in.CES > 7) {
		return Ticket{}, ValidationError{"CES va da 1 a 7"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO xla_responses (tenant_id, ticket_id, csat, ces, comment) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (ticket_id) DO UPDATE SET csat = EXCLUDED.csat, ces = EXCLUDED.ces, comment = EXCLUDED.comment`,
			tenantID, id, in.CSAT, in.CES, in.Comment)
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, "requester", "xla.measured", "ticket", id, in)
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

// loadDetails fetches status history and survey answers for the given tickets.
func (s *Service) loadDetails(ctx context.Context, tx pgx.Tx, ts []Ticket) error {
	if len(ts) == 0 {
		return nil
	}
	idx := map[string]int{}
	ids := make([]string, len(ts))
	for i, t := range ts {
		idx[t.ID] = i
		ids[i] = t.ID
	}
	rows, err := tx.Query(ctx, `SELECT ticket_id, status, at FROM ticket_status_events WHERE ticket_id = ANY($1::uuid[]) ORDER BY at, id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var ev StatusEvent
		if err := rows.Scan(&id, &ev.Status, &ev.At); err != nil {
			rows.Close()
			return err
		}
		ts[idx[id]].History = append(ts[idx[id]].History, ev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT ticket_id, csat, ces, comment FROM xla_responses WHERE ticket_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var sv Survey
		var csat, ces *int16
		if err := rows.Scan(&id, &csat, &ces, &sv.Comment); err != nil {
			return err
		}
		if csat != nil {
			v := int(*csat)
			sv.CSAT = &v
		}
		if ces != nil {
			v := int(*ces)
			sv.CES = &v
		}
		ts[idx[id]].Survey = &sv
	}
	return rows.Err()
}

// decorate computes SLA and XLA from the stored facts.
func (s *Service) decorate(t *Ticket, cfg Config) {
	if t.History == nil {
		t.History = []StatusEvent{}
	}
	in := sla.Input{OpenedAt: t.CreatedAt, Target: cfg.Policy.ResolutionMinutes[t.Priority]}
	if t.ResolvedAt != nil {
		in.ResolvedAt = *t.ResolvedAt
	}
	var open *sla.Interval
	for _, ev := range t.History {
		if ev.Status == "pending" && open == nil {
			open = &sla.Interval{Start: ev.At}
		} else if ev.Status != "pending" && open != nil {
			open.End = ev.At
			in.Pauses = append(in.Pauses, *open)
			open = nil
		}
	}
	if open != nil {
		in.Pauses = append(in.Pauses, *open)
	}
	t.SLA = sla.Evaluate(cfg.Calendar, in, s.Now())

	sig := xla.Signals{Sentiment: t.sentiment, Reopened: t.Reopened}
	if t.Survey != nil {
		sig.CSAT, sig.CES = t.Survey.CSAT, t.Survey.CES
	}
	t.XLA = xla.Score(sig, cfg.Weights, cfg.Thresholds)
}

func looksLikeUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}
