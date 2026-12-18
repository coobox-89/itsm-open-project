package admin

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Category groups tickets for routing and reporting.
type Category struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Color       string `json:"color"`
	Active      bool   `json:"active"`
	Tickets     int    `json:"tickets"`
}

// Person is an agent, admin or requester of the tenant.
type Person struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Email  string   `json:"email"`
	Role   string   `json:"role"`
	Team   string   `json:"team"`
	Skills []string `json:"skills"`
	Active bool     `json:"active"`
	// Manager names the person who approves this person's requests.
	Manager string `json:"manager"`
	// Organization is the customer company of a requester.
	Organization string `json:"organization"`
	Open         int    `json:"open"` // open tickets assigned to this person
	// Access tells whether the person can sign in: "active", "invited"
	// (no password yet) or "none". It is filled by the API, never saved.
	Access      string     `json:"access,omitempty"`
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
	// TwoFactor tells whether the person signs in with a second step.
	TwoFactor bool `json:"twoFactor,omitempty"`
}

// AuditEvent is one entry of the tamper-evident log.
type AuditEvent struct {
	ID       int64           `json:"id"`
	Actor    string          `json:"actor"`
	Action   string          `json:"action"`
	Entity   string          `json:"entity"`
	EntityID string          `json:"entityId"`
	Data     json.RawMessage `json:"data"`
	At       time.Time       `json:"at"`
	Hash     string          `json:"hash"`
}

var colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func uniqueViolation(err error, msg string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ValidationError{msg}
	}
	return err
}

func looksLikeUUID(s string) bool {
	return len(s) == 36 && strings.Count(s, "-") == 4
}

// Categories lists all categories with the number of tickets using them.
func (s *Service) Categories(ctx context.Context, tenantID string) ([]Category, error) {
	out := []Category{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.id, c.name, c.description, c.color, c.active,
				(SELECT count(*) FROM tickets t WHERE t.category = c.name)
			FROM categories c ORDER BY c.name`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Category
			if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.Color, &c.Active, &c.Tickets); err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (c *Category) normalize() error {
	c.Name = strings.TrimSpace(c.Name)
	c.Description = strings.TrimSpace(c.Description)
	if c.Name == "" || len(c.Name) > 80 {
		return ValidationError{"il nome della categoria è obbligatorio (massimo 80 caratteri)"}
	}
	if c.Color == "" {
		c.Color = "#3d5afe"
	}
	if !colorRe.MatchString(c.Color) {
		return ValidationError{"colore non valido (usa #RRGGBB)"}
	}
	return nil
}

// SaveCategory creates (empty ID) or updates a category.
func (s *Service) SaveCategory(ctx context.Context, tenantID, actor string, c Category) (Category, error) {
	if err := c.normalize(); err != nil {
		return Category{}, err
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if c.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO categories (tenant_id, name, description, color, active) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
				tenantID, c.Name, c.Description, c.Color, c.Active).Scan(&c.ID)
		} else {
			if !looksLikeUUID(c.ID) {
				return ErrNotFound
			}
			var old string
			err = tx.QueryRow(ctx, `SELECT name FROM categories WHERE id = $1`, c.ID).Scan(&old)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE categories SET name = $2, description = $3, color = $4, active = $5 WHERE id = $1`,
					c.ID, c.Name, c.Description, c.Color, c.Active)
			}
			if err == nil && old != c.Name {
				// Keep tickets attached to the renamed category.
				_, err = tx.Exec(ctx, `UPDATE tickets SET category = $2 WHERE category = $1`, old, c.Name)
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già una categoria con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "category.saved", "category", c.ID, c)
	})
	return c, err
}

// DeleteCategory removes a category that no ticket uses.
func (s *Service) DeleteCategory(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		var used int
		err := tx.QueryRow(ctx, `SELECT name, (SELECT count(*) FROM tickets t WHERE t.category = c.name) FROM categories c WHERE id = $1`, id).Scan(&name, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if used > 0 {
			return ValidationError{"la categoria è usata da alcuni ticket: disattivala invece di eliminarla"}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM categories WHERE id = $1`, id); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "category.deleted", "category", id, map[string]string{"name": name})
	})
}

// People lists the tenant's people with their open workload.
func (s *Service) People(ctx context.Context, tenantID string) ([]Person, error) {
	out := []Person{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT p.id, p.name, p.email, p.role, p.team, p.skills, p.active, p.manager, p.organization,
				(SELECT count(*) FROM tickets t WHERE t.assignee = p.name AND t.status NOT IN ('resolved', 'closed'))
			FROM people p ORDER BY p.role, p.name`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p Person
			if err := rows.Scan(&p.ID, &p.Name, &p.Email, &p.Role, &p.Team, &p.Skills, &p.Active, &p.Manager, &p.Organization, &p.Open); err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (p *Person) normalize() error {
	p.Name = strings.TrimSpace(p.Name)
	p.Email = strings.ToLower(strings.TrimSpace(p.Email))
	p.Team = strings.TrimSpace(p.Team)
	p.Manager = strings.TrimSpace(p.Manager)
	p.Organization = strings.TrimSpace(p.Organization)
	p.Access, p.LastLoginAt, p.TwoFactor = "", nil, false
	if len(p.Organization) > 120 {
		return ValidationError{"il nome dell'azienda è troppo lungo"}
	}
	if len(p.Manager) > 120 {
		return ValidationError{"il nome del responsabile è troppo lungo"}
	}
	if p.Name == "" || len(p.Name) > 120 {
		return ValidationError{"il nome è obbligatorio"}
	}
	if !strings.Contains(p.Email, "@") || strings.ContainsAny(p.Email, " \t") {
		return ValidationError{"email non valida"}
	}
	switch p.Role {
	case "":
		p.Role = "agent"
	case "admin", "agent", "requester":
	default:
		return ValidationError{"ruolo non valido: admin, agent o requester"}
	}
	skills := p.Skills[:0]
	for _, sk := range p.Skills {
		if sk = strings.TrimSpace(sk); sk != "" {
			skills = append(skills, sk)
		}
	}
	p.Skills = skills
	if p.Skills == nil {
		p.Skills = []string{}
	}
	return nil
}

// SavePerson creates (empty ID) or updates a person.
func (s *Service) SavePerson(ctx context.Context, tenantID, actor string, p Person) (Person, error) {
	if err := p.normalize(); err != nil {
		return Person{}, err
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if p.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO people (tenant_id, name, email, role, team, skills, active, manager, organization) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
				tenantID, p.Name, p.Email, p.Role, p.Team, p.Skills, p.Active, p.Manager, p.Organization).Scan(&p.ID)
		} else {
			if !looksLikeUUID(p.ID) {
				return ErrNotFound
			}
			var old string
			err = tx.QueryRow(ctx, `SELECT name FROM people WHERE id = $1`, p.ID).Scan(&old)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE people SET name = $2, email = $3, role = $4, team = $5, skills = $6, active = $7, manager = $8, organization = $9 WHERE id = $1`,
					p.ID, p.Name, p.Email, p.Role, p.Team, p.Skills, p.Active, p.Manager, p.Organization)
			}
			if err == nil && old != p.Name {
				// Keep assigned tickets and swarms attached to the renamed person.
				_, err = tx.Exec(ctx, `UPDATE tickets SET assignee = $2 WHERE assignee = $1`, old, p.Name)
				if err == nil {
					_, err = tx.Exec(ctx, `UPDATE ticket_swarm SET member = $2 WHERE member = $1`, old, p.Name)
				}
				if err == nil {
					_, err = tx.Exec(ctx, `UPDATE people SET manager = $2 WHERE manager = $1`, old, p.Name)
				}
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già una persona con questa email")
		}
		return db.Audit(ctx, tx, tenantID, actor, "person.saved", "person", p.ID, map[string]any{"name": p.Name, "role": p.Role, "active": p.Active})
	})
	return p, err
}

// Person returns one person of the directory.
func (s *Service) Person(ctx context.Context, tenantID, id string) (Person, error) {
	var p Person
	if !looksLikeUUID(id) {
		return p, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id, name, email, role, team, skills, active, manager, organization FROM people WHERE id = $1`, id).
			Scan(&p.ID, &p.Name, &p.Email, &p.Role, &p.Team, &p.Skills, &p.Active, &p.Manager, &p.Organization)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	return p, err
}

// Audit returns the latest audit events, newest first.
func (s *Service) Audit(ctx context.Context, tenantID string, limit int) ([]AuditEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := []AuditEvent{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, actor, action, entity, entity_id, data, at, hash FROM audit_events ORDER BY id DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e AuditEvent
			if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Entity, &e.EntityID, &e.Data, &e.At, &e.Hash); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}
