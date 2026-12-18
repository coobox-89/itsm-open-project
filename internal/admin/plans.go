package admin

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
)

// SLAPlan is the service level of a contract: its own hours, closing days
// and resolution targets. Companies linked to it have their tickets
// measured on it instead of on the desk's general calendar.
type SLAPlan struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Contract string     `json:"contract"`
	Hours    Hours      `json:"hours"`
	Targets  SLATargets `json:"targets"`
	// ClosedDates are extra closing days of the contract (YYYY-MM-DD).
	ClosedDates []string `json:"closedDates"`
	// ValidUntil ends the plan: after it the general calendar applies.
	ValidUntil string `json:"validUntil"`
	// Organizations are the companies on the plan.
	Organizations []string `json:"organizations"`
}

func (p *SLAPlan) normalize() error {
	p.Name = strings.Join(strings.Fields(p.Name), " ")
	p.Contract = strings.TrimSpace(p.Contract)
	if p.Name == "" || len([]rune(p.Name)) > 80 {
		return ValidationError{"il nome del piano è obbligatorio (massimo 80 caratteri)"}
	}
	if len([]rune(p.Contract)) > 120 {
		return ValidationError{"il riferimento al contratto è troppo lungo"}
	}
	// The general checks of hours and targets apply to a plan too.
	st := Defaults()
	st.Hours, st.SLA = p.Hours, p.Targets
	if err := st.Validate(); err != nil {
		return err
	}
	p.Hours, p.Targets = st.Hours, st.SLA
	seen := map[string]bool{}
	dates := []string{}
	for _, d := range p.ClosedDates {
		d = strings.TrimSpace(d)
		if d == "" || seen[d] {
			continue
		}
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return ValidationError{"giorno di chiusura non valido: " + d + " (AAAA-MM-GG)"}
		}
		seen[d] = true
		dates = append(dates, d)
	}
	if len(dates) > 100 {
		return ValidationError{"al massimo 100 giorni di chiusura per piano"}
	}
	sort.Strings(dates)
	p.ClosedDates = dates
	p.ValidUntil = strings.TrimSpace(p.ValidUntil)
	if p.ValidUntil != "" {
		if _, err := time.Parse("2006-01-02", p.ValidUntil); err != nil {
			return ValidationError{"data di scadenza non valida (AAAA-MM-GG)"}
		}
	}
	orgs := []string{}
	for _, o := range p.Organizations {
		if o = strings.TrimSpace(o); o != "" {
			orgs = append(orgs, o)
		}
	}
	p.Organizations = orgs
	return nil
}

// Calendar builds the SLA calendar of the plan: its hours, the national
// holidays when chosen, and its own closing days.
func (p SLAPlan) Calendar() sla.Calendar {
	st := Settings{Hours: p.Hours}
	cal := st.Calendar()
	closed := map[string]bool{}
	for _, d := range p.ClosedDates {
		closed[d] = true
	}
	national := cal.Holidays
	cal.Holidays = func(y int, m time.Month, d int) bool {
		if national != nil && national(y, m, d) {
			return true
		}
		return closed[time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Format("2006-01-02")]
	}
	return cal
}

// Policy returns the resolution targets of the plan.
func (p SLAPlan) Policy() sla.Policy {
	return Settings{SLA: p.Targets}.Policy()
}

// Expired reports whether the plan ended before the given day.
func (p SLAPlan) Expired(now time.Time) bool {
	return p.ValidUntil != "" && p.ValidUntil < now.Format("2006-01-02")
}

// SLAPlans lists the plans with the companies on each.
func (s *Service) SLAPlans(ctx context.Context, tenantID string) ([]SLAPlan, error) {
	out := []SLAPlan{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT p.id, p.name, p.contract, p.hours, p.targets, p.closed_dates, coalesce(to_char(p.valid_until, 'YYYY-MM-DD'), ''),
				coalesce((SELECT array_agg(o.name ORDER BY lower(o.name)) FROM organizations o WHERE o.sla_plan_id = p.id), '{}')
			FROM sla_plans p ORDER BY lower(p.name)`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (SLAPlan, error) {
			var p SLAPlan
			var hours, targets []byte
			if err := r.Scan(&p.ID, &p.Name, &p.Contract, &hours, &targets, &p.ClosedDates, &p.ValidUntil, &p.Organizations); err != nil {
				return p, err
			}
			if err := json.Unmarshal(hours, &p.Hours); err != nil {
				return p, err
			}
			return p, json.Unmarshal(targets, &p.Targets)
		})
		return err
	})
	return out, err
}

// SaveSLAPlan creates (empty ID) or updates a plan and links the companies
// listed in it; companies left out go back to the general calendar.
func (s *Service) SaveSLAPlan(ctx context.Context, tenantID, actor string, p SLAPlan) (SLAPlan, error) {
	if err := p.normalize(); err != nil {
		return SLAPlan{}, err
	}
	hours, _ := json.Marshal(p.Hours)
	targets, _ := json.Marshal(p.Targets)
	var until *string
	if p.ValidUntil != "" {
		until = &p.ValidUntil
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if p.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO sla_plans (tenant_id, name, contract, hours, targets, closed_dates, valid_until) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
				tenantID, p.Name, p.Contract, hours, targets, p.ClosedDates, until).Scan(&p.ID)
		} else {
			if !looksLikeUUID(p.ID) {
				return ErrNotFound
			}
			ct, e := tx.Exec(ctx, `UPDATE sla_plans SET name = $2, contract = $3, hours = $4, targets = $5, closed_dates = $6, valid_until = $7, updated_at = now() WHERE id = $1`,
				p.ID, p.Name, p.Contract, hours, targets, p.ClosedDates, until)
			err = e
			if err == nil && ct.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già un piano con questo nome")
		}
		if _, err := tx.Exec(ctx, `UPDATE organizations SET sla_plan_id = NULL WHERE sla_plan_id = $1 AND NOT (name = ANY($2))`, p.ID, p.Organizations); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE organizations SET sla_plan_id = $1 WHERE name = ANY($2)`, p.ID, p.Organizations)
		if err != nil {
			return err
		}
		if int(tag.RowsAffected()) != len(p.Organizations) {
			return ValidationError{"una delle aziende indicate non esiste in rubrica"}
		}
		return db.Audit(ctx, tx, tenantID, actor, "sla_plan.saved", "sla_plan", p.ID, map[string]any{"name": p.Name, "organizations": p.Organizations, "targets": p.Targets})
	})
	return p, err
}

// DeleteSLAPlan removes a plan; its companies go back to the general
// calendar.
func (s *Service) DeleteSLAPlan(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM sla_plans WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "sla_plan.deleted", "sla_plan", id, map[string]string{"name": name})
	})
}

// PlansByOrganization returns the plans in force, by lowercase company
// name.
func (s *Service) PlansByOrganization(ctx context.Context, tenantID string, now time.Time) (map[string]SLAPlan, error) {
	plans, err := s.SLAPlans(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := map[string]SLAPlan{}
	for _, p := range plans {
		if p.Expired(now) {
			continue
		}
		for _, o := range p.Organizations {
			out[strings.ToLower(o)] = p
		}
	}
	return out, nil
}
