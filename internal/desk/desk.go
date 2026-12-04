// Package desk holds the writing tools of the service desk: canned
// responses agents call up by keyword, macros that change a ticket in one
// click and the signatures that close the replies of each team.
package desk

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrNotFound is returned when a record does not exist in the tenant.
var ErrNotFound = errors.New("not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Service stores the tools and applies macros.
type Service struct {
	Pool    *pgxpool.Pool
	Tickets *ticket.Service
	// Move changes a ticket the way people do from its page, so a stage
	// change runs the process of the ticket type.
	Move func(ctx context.Context, tenantID, actor, id string, in ticket.UpdateInput) (ticket.Ticket, error)
}

func uniqueViolation(err error, msg string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ValidationError{msg}
	}
	return err
}

func looksLikeUUID(s string) bool { return len(s) == 36 && strings.Count(s, "-") == 4 }

// Response is a canned response.
type Response struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Keyword   string    `json:"keyword"`
	Body      string    `json:"body"`
	Active    bool      `json:"active"`
	UpdatedAt time.Time `json:"updatedAt"`
}

var keywordRe = regexp.MustCompile(`^[a-z0-9_-]{0,30}$`)

// Responses lists the canned responses; activeOnly for the editor.
func (s *Service) Responses(ctx context.Context, tenantID string, activeOnly bool) ([]Response, error) {
	out := []Response{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, keyword, body, active, updated_at FROM canned_responses
			WHERE active OR NOT $1 ORDER BY lower(name)`, activeOnly)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Response, error) {
			var x Response
			return x, r.Scan(&x.ID, &x.Name, &x.Keyword, &x.Body, &x.Active, &x.UpdatedAt)
		})
		return err
	})
	return out, err
}

// SaveResponse creates (empty ID) or updates a canned response.
func (s *Service) SaveResponse(ctx context.Context, tenantID, actor string, x Response) (Response, error) {
	x.Name = strings.TrimSpace(x.Name)
	x.Keyword = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(x.Keyword), "::")))
	x.Body = strings.TrimSpace(x.Body)
	if x.Name == "" || len([]rune(x.Name)) > 80 {
		return Response{}, ValidationError{"il nome è obbligatorio (massimo 80 caratteri)"}
	}
	if !keywordRe.MatchString(x.Keyword) {
		return Response{}, ValidationError{"la parola chiave usa solo lettere minuscole, numeri, - e _ (massimo 30)"}
	}
	if x.Body == "" || len(x.Body) > 20000 {
		return Response{}, ValidationError{"il testo è obbligatorio (massimo 20.000 caratteri)"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if x.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO canned_responses (tenant_id, name, keyword, body, active) VALUES ($1, $2, $3, $4, $5)
				RETURNING id, updated_at`, tenantID, x.Name, x.Keyword, x.Body, x.Active).Scan(&x.ID, &x.UpdatedAt)
		} else {
			if !looksLikeUUID(x.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE canned_responses SET name = $2, keyword = $3, body = $4, active = $5, updated_at = now() WHERE id = $1
				RETURNING updated_at`, x.ID, x.Name, x.Keyword, x.Body, x.Active).Scan(&x.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già una risposta con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "response.saved", "response", x.ID, map[string]any{"name": x.Name, "keyword": x.Keyword})
	})
	return x, err
}

// DeleteResponse removes a canned response.
func (s *Service) DeleteResponse(ctx context.Context, tenantID, actor, id string) error {
	return s.delete(ctx, tenantID, actor, "canned_responses", "response", id)
}

func (s *Service) delete(ctx context.Context, tenantID, actor, table, entity, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		col := "name"
		if table == "signatures" {
			col = "team"
		}
		err := tx.QueryRow(ctx, `DELETE FROM `+table+` WHERE id = $1 RETURNING `+col, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, entity+".deleted", entity, id, map[string]string{"name": name})
	})
}

// MacroActions are the changes a macro makes. Empty fields change nothing.
type MacroActions struct {
	Stage    string `json:"stage,omitempty"`
	Priority int    `json:"priority,omitempty"`
	Category string `json:"category,omitempty"`
	// Assignee is a person of the directory, or "me" for whoever runs it.
	Assignee   string   `json:"assignee,omitempty"`
	AddTags    []string `json:"addTags,omitempty"`
	RemoveTags []string `json:"removeTags,omitempty"`
	// Reply is sent to the requester; Note stays internal.
	Reply string `json:"reply,omitempty"`
	Note  string `json:"note,omitempty"`
}

// Macro is a named set of changes.
type Macro struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Actions   MacroActions `json:"actions"`
	Active    bool         `json:"active"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

func (m *Macro) normalize() error {
	m.Name = strings.TrimSpace(m.Name)
	if m.Name == "" || len([]rune(m.Name)) > 80 {
		return ValidationError{"il nome è obbligatorio (massimo 80 caratteri)"}
	}
	a := &m.Actions
	a.Stage, a.Category, a.Assignee = strings.TrimSpace(a.Stage), strings.TrimSpace(a.Category), strings.TrimSpace(a.Assignee)
	a.Reply, a.Note = strings.TrimSpace(a.Reply), strings.TrimSpace(a.Note)
	if a.Priority < 0 || a.Priority > 4 {
		return ValidationError{"la priorità va da 1 a 4"}
	}
	var err error
	if a.AddTags, err = ticket.NormalizeTags(a.AddTags); err != nil {
		return ValidationError{err.Error()}
	}
	if a.RemoveTags, err = ticket.NormalizeTags(a.RemoveTags); err != nil {
		return ValidationError{err.Error()}
	}
	if len(a.Reply) > 20000 || len(a.Note) > 20000 {
		return ValidationError{"testo troppo lungo (massimo 20.000 caratteri)"}
	}
	if a.Stage == "" && a.Priority == 0 && a.Category == "" && a.Assignee == "" && len(a.AddTags) == 0 && len(a.RemoveTags) == 0 && a.Reply == "" && a.Note == "" {
		return ValidationError{"scegli almeno un'azione"}
	}
	return nil
}

// Macros lists the macros; activeOnly for the ticket page.
func (s *Service) Macros(ctx context.Context, tenantID string, activeOnly bool) ([]Macro, error) {
	out := []Macro{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, actions, active, updated_at FROM macros WHERE active OR NOT $1 ORDER BY lower(name)`, activeOnly)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Macro, error) {
			var m Macro
			var raw []byte
			if err := r.Scan(&m.ID, &m.Name, &raw, &m.Active, &m.UpdatedAt); err != nil {
				return m, err
			}
			return m, json.Unmarshal(raw, &m.Actions)
		})
		return err
	})
	return out, err
}

// SaveMacro creates (empty ID) or updates a macro.
func (s *Service) SaveMacro(ctx context.Context, tenantID, actor string, m Macro) (Macro, error) {
	if err := m.normalize(); err != nil {
		return Macro{}, err
	}
	raw, err := json.Marshal(m.Actions)
	if err != nil {
		return Macro{}, err
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if m.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO macros (tenant_id, name, actions, active) VALUES ($1, $2, $3, $4) RETURNING id, updated_at`,
				tenantID, m.Name, raw, m.Active).Scan(&m.ID, &m.UpdatedAt)
		} else {
			if !looksLikeUUID(m.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE macros SET name = $2, actions = $3, active = $4, updated_at = now() WHERE id = $1 RETURNING updated_at`,
				m.ID, m.Name, raw, m.Active).Scan(&m.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già una macro con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "macro.saved", "macro", m.ID, map[string]any{"name": m.Name})
	})
	return m, err
}

// DeleteMacro removes a macro.
func (s *Service) DeleteMacro(ctx context.Context, tenantID, actor, id string) error {
	return s.delete(ctx, tenantID, actor, "macros", "macro", id)
}

// ApplyMacro runs a macro on a ticket: the changes first, then the reply
// and the note.
func (s *Service) ApplyMacro(ctx context.Context, tenantID, actor, macroID, ticketID string) (ticket.Ticket, error) {
	if !looksLikeUUID(macroID) {
		return ticket.Ticket{}, ErrNotFound
	}
	var m Macro
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `SELECT id, name, actions FROM macros WHERE id = $1 AND active`, macroID).Scan(&m.ID, &m.Name, &raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return json.Unmarshal(raw, &m.Actions)
	})
	if err != nil {
		return ticket.Ticket{}, err
	}
	cur, err := s.Tickets.Get(ctx, tenantID, ticketID)
	if err != nil {
		return ticket.Ticket{}, err
	}
	a := m.Actions
	in := ticket.UpdateInput{AddTags: a.AddTags}
	if a.Priority > 0 {
		in.Priority = &a.Priority
	}
	if a.Category != "" {
		in.Category = &a.Category
	}
	if a.Assignee != "" {
		who := a.Assignee
		if strings.EqualFold(who, "me") {
			who = actor
		}
		in.Assignee = &who
	}
	if len(a.RemoveTags) > 0 {
		drop := map[string]bool{}
		for _, t := range a.RemoveTags {
			drop[strings.ToLower(t)] = true
		}
		keep := []string{}
		for _, t := range cur.Tags {
			if !drop[strings.ToLower(t)] {
				keep = append(keep, t)
			}
		}
		in.Tags = &keep
	}
	// The reply goes first: a macro that answers and resolves leaves the
	// answer before the resolution, as an agent would.
	if a.Reply != "" {
		if _, err := s.Tickets.AddComment(ctx, tenantID, actor, ticketID, ticket.CommentInput{Kind: "reply", Body: Render(a.Reply, cur, actor)}); err != nil {
			return ticket.Ticket{}, err
		}
	}
	if a.Note != "" {
		if _, err := s.Tickets.AddComment(ctx, tenantID, actor, ticketID, ticket.CommentInput{Kind: "note", Body: Render(a.Note, cur, actor)}); err != nil {
			return ticket.Ticket{}, err
		}
	}
	if a.Stage != "" && a.Stage != cur.Stage {
		in.Stage = &a.Stage
	}
	move := s.Move
	if move == nil {
		move = s.Tickets.Update
	}
	t, err := move(ctx, tenantID, actor, ticketID, in)
	if err != nil {
		return ticket.Ticket{}, err
	}
	_ = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return db.Audit(ctx, tx, tenantID, actor, "macro.applied", "ticket", ticketID, map[string]string{"macro": m.Name})
	})
	return t, nil
}

// Render fills the placeholders of a text written for a ticket:
// {{ticket.key}}, {{ticket.title}}, {{ticket.requester}},
// {{requester.name}}, {{ticket.organization}} and {{agent.name}}.
func Render(tpl string, t ticket.Ticket, agent string) string {
	first := strings.Fields(t.Requester)
	name := t.Requester
	if len(first) > 0 && !strings.Contains(first[0], "@") {
		name = first[0]
	}
	return strings.NewReplacer(
		"{{ticket.key}}", t.Key, "{{ticket.title}}", t.Title, "{{ticket.requester}}", t.Requester,
		"{{requester.name}}", name, "{{ticket.organization}}", t.Organization, "{{agent.name}}", agent,
	).Replace(tpl)
}

// Signature closes the replies of a team; Team "" is everyone else.
type Signature struct {
	ID        string    `json:"id"`
	Team      string    `json:"team"`
	Body      string    `json:"body"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Signatures lists the signatures.
func (s *Service) Signatures(ctx context.Context, tenantID string) ([]Signature, error) {
	out := []Signature{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, team, body, updated_at FROM signatures ORDER BY team <> '', lower(team)`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Signature, error) {
			var x Signature
			return x, r.Scan(&x.ID, &x.Team, &x.Body, &x.UpdatedAt)
		})
		return err
	})
	return out, err
}

// SaveSignature creates or replaces the signature of a team.
func (s *Service) SaveSignature(ctx context.Context, tenantID, actor string, x Signature) (Signature, error) {
	x.Team = strings.TrimSpace(x.Team)
	x.Body = strings.TrimSpace(x.Body)
	if x.Body == "" || len(x.Body) > 2000 {
		return Signature{}, ValidationError{"il testo della firma è obbligatorio (massimo 2.000 caratteri)"}
	}
	if len(x.Team) > 120 {
		return Signature{}, ValidationError{"nome del gruppo troppo lungo"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if x.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO signatures (tenant_id, team, body) VALUES ($1, $2, $3) RETURNING id, updated_at`,
				tenantID, x.Team, x.Body).Scan(&x.ID, &x.UpdatedAt)
		} else {
			if !looksLikeUUID(x.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE signatures SET team = $2, body = $3, updated_at = now() WHERE id = $1 RETURNING updated_at`,
				x.ID, x.Team, x.Body).Scan(&x.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "questo gruppo ha già una firma")
		}
		return db.Audit(ctx, tx, tenantID, actor, "signature.saved", "signature", x.ID, map[string]string{"team": x.Team})
	})
	return x, err
}

// DeleteSignature removes a signature.
func (s *Service) DeleteSignature(ctx context.Context, tenantID, actor, id string) error {
	return s.delete(ctx, tenantID, actor, "signatures", "signature", id)
}

// SignatureFor returns the signature of the person's team (or the general
// one), with {{agent.name}}, {{agent.email}}, {{agent.team}} filled in.
func (s *Service) SignatureFor(ctx context.Context, tenantID, name, email string) (string, error) {
	var body, team string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT team FROM people WHERE lower(email) = lower($1) OR lower(name) = lower($2) ORDER BY lower(email) = lower($1) DESC LIMIT 1`,
			email, name).Scan(&team)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT body FROM signatures WHERE team = $1 OR team = '' ORDER BY team = '' LIMIT 1`, team).Scan(&body)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil || body == "" {
		return "", err
	}
	return strings.NewReplacer("{{agent.name}}", name, "{{agent.email}}", email, "{{agent.team}}", team).Replace(body), nil
}
