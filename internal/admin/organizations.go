package admin

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Organization is a customer company served by the desk.
type Organization struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Domains []string `json:"domains"`
	VAT     string   `json:"vat"`
	Phone   string   `json:"phone"`
	Notes   string   `json:"notes"`
	Active  bool     `json:"active"`
	// SLAPlan names the plan of the company's contract, set from the plan.
	SLAPlan string `json:"slaPlan"`
	// People and Open are counted for the console.
	People int `json:"people"`
	Open   int `json:"open"`
}

func (o *Organization) normalize() error {
	o.Name = strings.Join(strings.Fields(o.Name), " ")
	o.VAT = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(o.VAT), " ", ""))
	o.Phone = strings.TrimSpace(o.Phone)
	o.Notes = strings.TrimSpace(o.Notes)
	if o.Name == "" || len([]rune(o.Name)) > 120 {
		return ValidationError{"il nome dell'azienda è obbligatorio (massimo 120 caratteri)"}
	}
	if len(o.VAT) > 30 || len(o.Phone) > 40 || len(o.Notes) > 4000 {
		return ValidationError{"partita IVA, telefono o note troppo lunghi"}
	}
	doms := []string{}
	seen := map[string]bool{}
	for _, d := range o.Domains {
		d = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(d), "@")))
		if d == "" || seen[d] {
			continue
		}
		if !strings.Contains(d, ".") || strings.ContainsAny(d, " @/\\,;") || len(d) > 120 {
			return ValidationError{"dominio non valido: " + d + " (es. cliente.it)"}
		}
		seen[d] = true
		doms = append(doms, d)
	}
	if len(doms) > 20 {
		return ValidationError{"al massimo 20 domini per azienda"}
	}
	o.Domains = doms
	return nil
}

// Organizations lists the customer companies with their people and open
// tickets.
func (s *Service) Organizations(ctx context.Context, tenantID string) ([]Organization, error) {
	out := []Organization{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT o.id, o.name, o.domains, o.vat, o.phone, o.notes, o.active,
				coalesce((SELECT p.name FROM sla_plans p WHERE p.id = o.sla_plan_id), ''),
				(SELECT count(*) FROM people p WHERE p.organization = o.name),
				(SELECT count(*) FROM tickets t WHERE t.organization = o.name AND t.status NOT IN ('resolved', 'closed'))
			FROM organizations o ORDER BY lower(o.name)`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Organization, error) {
			var o Organization
			return o, r.Scan(&o.ID, &o.Name, &o.Domains, &o.VAT, &o.Phone, &o.Notes, &o.Active, &o.SLAPlan, &o.People, &o.Open)
		})
		return err
	})
	return out, err
}

// SaveOrganization creates (empty ID) or updates a company. A new name
// follows on its people and tickets.
func (s *Service) SaveOrganization(ctx context.Context, tenantID, actor string, o Organization) (Organization, error) {
	if err := o.normalize(); err != nil {
		return Organization{}, err
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if o.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO organizations (tenant_id, name, domains, vat, phone, notes, active) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
				tenantID, o.Name, o.Domains, o.VAT, o.Phone, o.Notes, o.Active).Scan(&o.ID)
		} else {
			if !looksLikeUUID(o.ID) {
				return ErrNotFound
			}
			var old string
			err = tx.QueryRow(ctx, `SELECT name FROM organizations WHERE id = $1`, o.ID).Scan(&old)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err == nil {
				_, err = tx.Exec(ctx, `UPDATE organizations SET name = $2, domains = $3, vat = $4, phone = $5, notes = $6, active = $7 WHERE id = $1`,
					o.ID, o.Name, o.Domains, o.VAT, o.Phone, o.Notes, o.Active)
			}
			if err == nil && old != o.Name {
				if _, err = tx.Exec(ctx, `UPDATE people SET organization = $2 WHERE organization = $1`, old, o.Name); err == nil {
					_, err = tx.Exec(ctx, `UPDATE tickets SET organization = $2 WHERE organization = $1`, old, o.Name)
				}
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già un'azienda con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "organization.saved", "organization", o.ID, map[string]any{"name": o.Name, "domains": o.Domains, "active": o.Active})
	})
	return o, err
}

// DeleteOrganization removes a company no ticket names; its people stay
// in the directory without a company.
func (s *Service) DeleteOrganization(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		var used int
		err := tx.QueryRow(ctx, `SELECT name, (SELECT count(*) FROM tickets t WHERE t.organization = o.name) FROM organizations o WHERE id = $1`, id).Scan(&name, &used)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if used > 0 {
			return ValidationError{"l'azienda ha dei ticket: disattivala invece di eliminarla"}
		}
		if _, err := tx.Exec(ctx, `UPDATE people SET organization = '' WHERE organization = $1`, name); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, id); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "organization.deleted", "organization", id, map[string]string{"name": name})
	})
}
