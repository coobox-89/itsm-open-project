package ticket

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// ReportRow is one group of the ticket report: a team, a person, a
// company, a category or a type.
type ReportRow struct {
	Group    string `json:"group"`
	Opened   int    `json:"opened"`
	Resolved int    `json:"resolved"`
	Open     int    `json:"open"`
	Breached int    `json:"breached"`
	// AvgHours is the average time from opening to resolution of the
	// tickets resolved in the period, in hours on the clock.
	AvgHours float64 `json:"avgHours"`
	// Minutes is the time worked in the period.
	Minutes int `json:"minutes"`
}

// ReportGroups are the ways the report can group tickets.
var ReportGroups = map[string]string{
	// The team is the support group of the ticket, or the team of the
	// person it is assigned to.
	"team":         `coalesce(nullif(t.fields->>'group', ''), (SELECT p.team FROM people p WHERE p.name = t.assignee AND p.team <> '' LIMIT 1), '')`,
	"assignee":     `t.assignee`,
	"organization": `t.organization`,
	"category":     `t.category`,
	"type":         `t.type`,
}

// ReportQuery is a period, inclusive, and a grouping.
type ReportQuery struct {
	From, To string
	By       string
}

// Report counts the tickets of a period by group: opened, resolved, still
// open, past the SLA, the average resolution time and the time worked.
func (s *Service) Report(ctx context.Context, tenantID string, q ReportQuery) ([]ReportRow, error) {
	expr, ok := ReportGroups[q.By]
	if !ok {
		return nil, ValidationError{"raggruppamento non valido: usa team, assignee, organization, category o type"}
	}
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
	end := to.AddDate(0, 0, 1)
	out := []ReportRow{}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		sql := fmt.Sprintf(`WITH g AS (
				SELECT t.id, %[1]s AS k, t.created_at, t.resolved_at, t.status, t.sla_breached_at FROM tickets t
				WHERE t.merged_into = '' AND (t.created_at >= $1 AND t.created_at < $2 OR t.resolved_at >= $1 AND t.resolved_at < $2
					OR t.status NOT IN ('resolved', 'closed'))
			), w AS (
				SELECT %[1]s AS k, sum(e.minutes)::int AS minutes FROM time_entries e JOIN tickets t ON t.id = e.ticket_id
				WHERE e.work_date >= $1::date AND e.work_date < $2::date GROUP BY 1
			), c AS (
				SELECT k,
					count(*) FILTER (WHERE created_at >= $1 AND created_at < $2)::int AS opened,
					count(*) FILTER (WHERE resolved_at >= $1 AND resolved_at < $2)::int AS resolved,
					count(*) FILTER (WHERE status NOT IN ('resolved', 'closed'))::int AS open,
					count(*) FILTER (WHERE sla_breached_at >= $1 AND sla_breached_at < $2)::int AS breached,
					coalesce(avg(extract(epoch FROM resolved_at - created_at) / 3600) FILTER (WHERE resolved_at >= $1 AND resolved_at < $2), 0)::float8 AS avg_hours
				FROM g GROUP BY k
			)
			SELECT coalesce(c.k, w.k), coalesce(c.opened, 0), coalesce(c.resolved, 0), coalesce(c.open, 0), coalesce(c.breached, 0),
				coalesce(c.avg_hours, 0), coalesce(w.minutes, 0)
			FROM c FULL JOIN w ON w.k = c.k
			ORDER BY coalesce(c.opened, 0) + coalesce(c.open, 0) DESC, 1 LIMIT 500`, expr)
		rows, err := tx.Query(ctx, sql, from, end)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (ReportRow, error) {
			var x ReportRow
			err := r.Scan(&x.Group, &x.Opened, &x.Resolved, &x.Open, &x.Breached, &x.AvgHours, &x.Minutes)
			x.AvgHours = float64(int(x.AvgHours*10+0.5)) / 10
			return x, err
		})
		return err
	})
	return out, err
}
