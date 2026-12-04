package ticket

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Working together on a ticket: followers, mentions in messages, who is
// looking at it right now, and checklists.

// Follow adds or removes a person among the followers of a ticket.
func (s *Service) Follow(ctx context.Context, tenantID, person, id string, on bool) ([]string, error) {
	if !looksLikeUUID(id) {
		return nil, ErrNotFound
	}
	var out []string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		var err error
		if on {
			_, err = tx.Exec(ctx, `INSERT INTO ticket_followers (tenant_id, ticket_id, person) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, tenantID, id, person)
		} else {
			_, err = tx.Exec(ctx, `DELETE FROM ticket_followers WHERE ticket_id = $1 AND person = $2`, id, person)
		}
		if err != nil {
			return err
		}
		out, err = followers(ctx, tx, id)
		return err
	})
	return out, err
}

func followers(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT person FROM ticket_followers WHERE ticket_id = $1 ORDER BY created_at, person`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if out == nil {
		out = []string{}
	}
	return out, err
}

// Followers lists who follows a ticket (for notifications).
func (s *Service) Followers(ctx context.Context, tenantID, id string) ([]string, error) {
	var out []string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = followers(ctx, tx, id)
		return err
	})
	return out, err
}

// mentioned finds the people of the service desk named with @ in a text,
// longest names first so "@Anna Maria Rossi" is not read as "@Anna Maria".
func mentioned(ctx context.Context, tx pgx.Tx, body, actor string) ([]string, error) {
	if !strings.Contains(body, "@") {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT name FROM people WHERE active AND role <> 'requester'`)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	text := strings.ToLower(body)
	var out []string
	for _, n := range names {
		tok := "@" + strings.ToLower(n)
		i := strings.Index(text, tok)
		if i < 0 {
			continue
		}
		// The name must end there: "@Anna" does not mention "Annalisa".
		if end := i + len(tok); end < len(text) {
			r, _ := utf8.DecodeRuneInString(text[end:])
			if isNameRune(r) {
				continue
			}
		}
		text = strings.ReplaceAll(text, tok, "")
		if !strings.EqualFold(n, actor) {
			out = append(out, n)
		}
	}
	return out, nil
}

func isNameRune(r rune) bool {
	return r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127 && r != utf8.RuneError
}

// Viewer is someone else who has the ticket open.
type Viewer struct {
	Person  string    `json:"person"`
	Editing bool      `json:"editing"`
	SeenAt  time.Time `json:"seenAt"`
}

// presenceWindow is how long a heartbeat keeps a person on the ticket.
const presenceWindow = 45 * time.Second

// Presence records that the person has the ticket open (and whether they
// are writing) and returns the others who have it open.
func (s *Service) Presence(ctx context.Context, tenantID, person, id string, editing bool) ([]Viewer, error) {
	if !looksLikeUUID(id) {
		return nil, ErrNotFound
	}
	out := []Viewer{}
	now := s.Now()
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_presence (tenant_id, ticket_id, person, editing, seen_at) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (ticket_id, person) DO UPDATE SET editing = EXCLUDED.editing, seen_at = EXCLUDED.seen_at`, tenantID, id, person, editing, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM ticket_presence WHERE seen_at < $1`, now.Add(-10*time.Minute)); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT person, editing, seen_at FROM ticket_presence WHERE ticket_id = $1 AND person <> $2 AND seen_at > $3 ORDER BY seen_at DESC`,
			id, person, now.Add(-presenceWindow))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Viewer, error) {
			var v Viewer
			return v, r.Scan(&v.Person, &v.Editing, &v.SeenAt)
		})
		return err
	})
	return out, err
}

// Leave removes the person from the ticket at once (the page was closed).
func (s *Service) Leave(ctx context.Context, tenantID, person, id string) error {
	if !looksLikeUUID(id) {
		return nil
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM ticket_presence WHERE ticket_id = $1 AND person = $2`, id, person)
		return err
	})
}

// ChecklistItem is one step of the checklist of a ticket.
type ChecklistItem struct {
	ID     string     `json:"id"`
	Text   string     `json:"text"`
	Done   bool       `json:"done"`
	DoneBy string     `json:"doneBy,omitempty"`
	DoneAt *time.Time `json:"doneAt,omitempty"`
}

func checklist(ctx context.Context, tx pgx.Tx, id string) ([]ChecklistItem, error) {
	rows, err := tx.Query(ctx, `SELECT id, text, done, done_by, done_at FROM ticket_checklist WHERE ticket_id = $1 ORDER BY position, created_at`, id)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChecklistItem, error) {
		var c ChecklistItem
		return c, r.Scan(&c.ID, &c.Text, &c.Done, &c.DoneBy, &c.DoneAt)
	})
	if out == nil {
		out = []ChecklistItem{}
	}
	return out, err
}

const maxChecklist = 100

// AddChecklist appends steps to the checklist of a ticket.
func (s *Service) AddChecklist(ctx context.Context, tenantID, actor, id string, items []string) ([]ChecklistItem, error) {
	clean := cleanItems(items)
	if len(clean) == 0 {
		return nil, ValidationError{"scrivi almeno un punto (massimo 300 caratteri)"}
	}
	if !looksLikeUUID(id) {
		return nil, ErrNotFound
	}
	var out []ChecklistItem
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		if err := appendItems(ctx, tx, tenantID, id, clean); err != nil {
			return err
		}
		var err error
		out, err = checklist(ctx, tx, id)
		return err
	})
	return out, err
}

func cleanItems(items []string) []string {
	var out []string
	for _, it := range items {
		it = strings.TrimSpace(it)
		if it != "" && utf8.RuneCountInString(it) <= 300 {
			out = append(out, it)
		}
	}
	return out
}

func appendItems(ctx context.Context, tx pgx.Tx, tenantID, id string, items []string) error {
	var n, last int
	if err := tx.QueryRow(ctx, `SELECT count(*), coalesce(max(position), 0) FROM ticket_checklist WHERE ticket_id = $1`, id).Scan(&n, &last); err != nil {
		return err
	}
	if n+len(items) > maxChecklist {
		return ValidationError{"una checklist ha al massimo 100 punti"}
	}
	_, err := tx.Exec(ctx, `INSERT INTO ticket_checklist (tenant_id, ticket_id, position, text)
		SELECT $1, $2, $3 + i, t FROM unnest($4::text[]) WITH ORDINALITY AS x(t, i)`, tenantID, id, last, items)
	return err
}

// CheckItem marks a step done or not done.
func (s *Service) CheckItem(ctx context.Context, tenantID, actor, itemID string, done bool) (ChecklistItem, error) {
	if !looksLikeUUID(itemID) {
		return ChecklistItem{}, ErrNotFound
	}
	var c ChecklistItem
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		by, at := "", (*time.Time)(nil)
		if done {
			now := s.Now()
			by, at = actor, &now
		}
		var ticketID string
		err := tx.QueryRow(ctx, `UPDATE ticket_checklist SET done = $2, done_by = $3, done_at = $4 WHERE id = $1
			RETURNING id, text, done, done_by, done_at, ticket_id`, itemID, done, by, at).Scan(&c.ID, &c.Text, &c.Done, &c.DoneBy, &c.DoneAt, &ticketID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, ticketID, s.Now())
		return err
	})
	return c, err
}

// DeleteItem removes a step from a checklist.
func (s *Service) DeleteItem(ctx context.Context, tenantID, itemID string) error {
	if !looksLikeUUID(itemID) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM ticket_checklist WHERE id = $1`, itemID)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// ApplyTemplate copies the steps of a checklist template to a ticket.
func (s *Service) ApplyTemplate(ctx context.Context, tenantID, actor, id, templateID string) ([]ChecklistItem, error) {
	if !looksLikeUUID(id) || !looksLikeUUID(templateID) {
		return nil, ErrNotFound
	}
	var out []ChecklistItem
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		var items []string
		err := tx.QueryRow(ctx, `SELECT items FROM checklist_templates WHERE id = $1`, templateID).Scan(&items)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := appendItems(ctx, tx, tenantID, id, items); err != nil {
			return err
		}
		out, err = checklist(ctx, tx, id)
		return err
	})
	return out, err
}

// autoChecklists adds the automatic templates of the ticket's type and
// category to a new ticket.
func autoChecklists(ctx context.Context, tx pgx.Tx, tenantID string, t Ticket) error {
	_, err := tx.Exec(ctx, `INSERT INTO ticket_checklist (tenant_id, ticket_id, position, text)
		SELECT $1, $2, row_number() OVER (ORDER BY c.name, x.i), x.t
		FROM checklist_templates c, unnest(c.items) WITH ORDINALITY AS x(t, i)
		WHERE c.auto AND (c.ticket_type = '' OR c.ticket_type = $3) AND (c.category = '' OR lower(c.category) = lower($4))
		LIMIT 100`, tenantID, t.ID, t.Type, t.Category)
	return err
}

// ChecklistTemplate is a list of steps used again and again.
type ChecklistTemplate struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	TicketType string    `json:"ticketType"`
	Category   string    `json:"category"`
	Items      []string  `json:"items"`
	Auto       bool      `json:"auto"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

// ChecklistTemplates lists the templates.
func (s *Service) ChecklistTemplates(ctx context.Context, tenantID string) ([]ChecklistTemplate, error) {
	out := []ChecklistTemplate{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, ticket_type, category, items, auto, updated_at FROM checklist_templates ORDER BY lower(name)`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ChecklistTemplate, error) {
			var c ChecklistTemplate
			return c, r.Scan(&c.ID, &c.Name, &c.TicketType, &c.Category, &c.Items, &c.Auto, &c.UpdatedAt)
		})
		return err
	})
	return out, err
}

// SaveChecklistTemplate creates or updates a template.
func (s *Service) SaveChecklistTemplate(ctx context.Context, tenantID, actor string, c ChecklistTemplate) (ChecklistTemplate, error) {
	c.Name = strings.TrimSpace(c.Name)
	c.Category = strings.TrimSpace(c.Category)
	c.Items = cleanItems(c.Items)
	if n := utf8.RuneCountInString(c.Name); n < 1 || n > 120 {
		return ChecklistTemplate{}, ValidationError{"dai un nome al modello"}
	}
	if len(c.Items) == 0 || len(c.Items) > maxChecklist {
		return ChecklistTemplate{}, ValidationError{"un modello ha da 1 a 100 punti, di massimo 300 caratteri"}
	}
	if c.TicketType != "" && typePrefix[c.TicketType] == "" {
		return ChecklistTemplate{}, ValidationError{"tipo di ticket non valido"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if c.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO checklist_templates (tenant_id, name, ticket_type, category, items, auto) VALUES ($1, $2, $3, $4, $5, $6)
				RETURNING id, updated_at`, tenantID, c.Name, c.TicketType, c.Category, c.Items, c.Auto).Scan(&c.ID, &c.UpdatedAt)
		} else {
			if !looksLikeUUID(c.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE checklist_templates SET name = $2, ticket_type = $3, category = $4, items = $5, auto = $6, updated_at = now()
				WHERE id = $1 RETURNING updated_at`, c.ID, c.Name, c.TicketType, c.Category, c.Items, c.Auto).Scan(&c.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return ValidationError{"esiste già un modello con questo nome"}
			}
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "checklist.saved", "checklist", c.ID, map[string]any{"name": c.Name, "items": len(c.Items)})
	})
	return c, err
}

// DeleteChecklistTemplate removes a template; checklists already on
// tickets stay.
func (s *Service) DeleteChecklistTemplate(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM checklist_templates WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "checklist.deleted", "checklist", id, map[string]string{"name": name})
	})
}
