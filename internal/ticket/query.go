package ticket

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
)

// Views are the quick filters of the ticket list. The SLA ones (attention,
// at_risk, breached) depend on the business calendar, so they are computed
// in Go over the open tickets; the others are plain SQL.
var Views = []string{"open", "attention", "at_risk", "breached", "unassigned", "pending", "done", "all"}

var slaViews = map[string]bool{"attention": true, "at_risk": true, "breached": true}

// Sorts are the orders the list offers.
var Sorts = map[string]string{
	"recent":   "created_at DESC, id DESC",
	"oldest":   "created_at ASC, id ASC",
	"updated":  "updated_at DESC, id DESC",
	"priority": "priority ASC, created_at DESC, id DESC",
}

// Query selects one page of the ticket list.
type Query struct {
	View string
	// Type, when set, limits the list to one ticket type.
	Type   string
	Q      string
	Sort   string
	Offset int
	Limit  int
	// Requesters, when set, limits the list to tickets opened by these
	// people (names or addresses, matched case-insensitively).
	Requesters []string
	// Organization and Tag narrow the list to one company or one tag.
	Organization string
	Tag          string
}

// Page is one page of the list with the size of every view, so the filter
// chips can show their counts without loading anything else.
type Page struct {
	Items  []Ticket       `json:"items"`
	Total  int            `json:"total"`
	Offset int            `json:"offset"`
	Limit  int            `json:"limit"`
	Counts map[string]int `json:"counts"`
	// OpenByType counts the open tickets of each type the person may see,
	// regardless of search, view and type filter: the menu shows them.
	OpenByType map[string]int `json:"openByType"`
}

// Normalize fills defaults and rejects unknown values.
func (q *Query) Normalize() error {
	if q.View == "" {
		q.View = "open"
	}
	ok := false
	for _, v := range Views {
		ok = ok || v == q.View
	}
	if !ok {
		return ValidationError{"vista non valida"}
	}
	if q.Type == "service_request" {
		q.Type = TypeRequest
	}
	if _, ok := typePrefix[q.Type]; q.Type != "" && !ok {
		return ValidationError{"tipo non valido"}
	}
	if q.Sort == "" {
		q.Sort = "recent"
	}
	if _, ok := Sorts[q.Sort]; !ok {
		return ValidationError{"ordinamento non valido"}
	}
	q.Q = strings.TrimSpace(q.Q)
	q.Organization, q.Tag = strings.TrimSpace(q.Organization), strings.TrimSpace(q.Tag)
	if len(q.Q) > 200 {
		return ValidationError{"ricerca troppo lunga (massimo 200 caratteri)"}
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 25
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	return nil
}

// where builds the conditions shared by every view: who may see the ticket
// and the search terms. Every term must appear in the code, title,
// description, requester, assignee or category (up to eight terms).
func (q Query) where() (string, []any) {
	conds := []string{"true"}
	args := []any{}
	add := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q.Requesters != nil {
		conds = append(conds, "lower(trim(t.requester)) = ANY("+add(q.Requesters)+"::text[])")
	}
	if q.Type != "" {
		conds = append(conds, "t.type = "+add(q.Type))
	}
	if q.Organization != "" {
		conds = append(conds, "t.organization = "+add(q.Organization))
	}
	if q.Tag != "" {
		conds = append(conds, add(q.Tag)+" = ANY(t.tags)")
	}
	for i, term := range strings.Fields(fold(q.Q)) {
		if i == 8 {
			break
		}
		like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(term) + "%"
		conds = append(conds, "t.search_text LIKE "+add(like))
	}
	return strings.Join(conds, " AND "), args
}

// The accents folded by the search_text column (migration 00006).
const accented, plain = "àáâäèéêëìíîïòóôöùúûü", "aaaaeeeeiiiioooouuuu"

// fold lowercases and strips the same accents as the search_text column.
func fold(s string) string {
	s = strings.ToLower(s)
	from, to := []rune(accented), []rune(plain)
	return strings.Map(func(r rune) rune {
		for i, a := range from {
			if r == a {
				return to[i]
			}
		}
		return r
	}, s)
}

// viewSQL holds the conditions of the plain views; queries alias tickets as t.
var viewSQL = map[string]string{
	"open":       "t.status NOT IN ('resolved', 'closed')",
	"unassigned": "t.status NOT IN ('resolved', 'closed') AND t.assignee = ''",
	"pending":    "t.status = 'pending'",
	"done":       "t.status IN ('resolved', 'closed')",
	"all":        "true",
}

// slaRow is the little the SLA views need to know about an open ticket.
type slaRow struct {
	t       Ticket
	updated time.Time
	state   string
}

// Search returns one page of the list.
func (s *Service) Search(ctx context.Context, tenantID string, q Query) (Page, error) {
	if err := q.Normalize(); err != nil {
		return Page{}, err
	}
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Page{}, err
	}
	page := Page{Items: []Ticket{}, Offset: q.Offset, Limit: q.Limit, Counts: map[string]int{}}
	where, args := q.where()
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var open, unassigned, pending, done, all int
		if err := tx.QueryRow(ctx, `SELECT
				count(*) FILTER (WHERE `+viewSQL["open"]+`),
				count(*) FILTER (WHERE `+viewSQL["unassigned"]+`),
				count(*) FILTER (WHERE `+viewSQL["pending"]+`),
				count(*) FILTER (WHERE `+viewSQL["done"]+`),
				count(*)
			FROM tickets t WHERE `+where, args...).Scan(&open, &unassigned, &pending, &done, &all); err != nil {
			return err
		}
		page.Counts = map[string]int{"open": open, "unassigned": unassigned, "pending": pending, "done": done, "all": all}

		visible, vargs := Query{Requesters: q.Requesters}.where()
		rows, err := tx.Query(ctx, `SELECT t.type, count(*) FROM tickets t WHERE `+visible+` AND `+viewSQL["open"]+` GROUP BY t.type`, vargs...)
		if err != nil {
			return err
		}
		page.OpenByType = map[string]int{}
		for _, typ := range Types {
			page.OpenByType[typ] = 0
		}
		for rows.Next() {
			var typ string
			var n int
			if err := rows.Scan(&typ, &n); err != nil {
				rows.Close()
				return err
			}
			page.OpenByType[typ] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		// SLA state of every open ticket that matches: needed for the counts
		// of the SLA views, and for their pages.
		slaRows, err := s.slaStates(ctx, tx, cfg, where, args)
		if err != nil {
			return err
		}
		for _, r := range slaRows {
			if r.state == "at_risk" || r.state == "breached" {
				page.Counts["attention"]++
				page.Counts[r.state]++
			}
		}
		for _, v := range []string{"attention", "at_risk", "breached"} {
			page.Counts[v] += 0
		}

		var ids []string
		if slaViews[q.View] {
			sel := []slaRow{}
			for _, r := range slaRows {
				if r.state == q.View || (q.View == "attention" && (r.state == "at_risk" || r.state == "breached")) {
					sel = append(sel, r)
				}
			}
			sortRows(sel, q.Sort)
			page.Total = len(sel)
			for i := q.Offset; i < len(sel) && i < q.Offset+q.Limit; i++ {
				ids = append(ids, sel[i].t.ID)
			}
			if len(ids) == 0 {
				return nil
			}
			page.Items, err = fetch(ctx, tx, `t.id = ANY($1::uuid[])`, []any{ids}, "")
			if err != nil {
				return err
			}
			order := map[string]int{}
			for i, id := range ids {
				order[id] = i
			}
			sort.Slice(page.Items, func(i, j int) bool { return order[page.Items[i].ID] < order[page.Items[j].ID] })
		} else {
			page.Total = page.Counts[q.View]
			n := len(args)
			page.Items, err = fetch(ctx, tx, where+" AND "+viewSQL[q.View],
				append(args, q.Limit, q.Offset), fmt.Sprintf(" ORDER BY %s LIMIT $%d OFFSET $%d", Sorts[q.Sort], n+1, n+2))
			if err != nil {
				return err
			}
		}
		return s.loadDetails(ctx, tx, page.Items)
	})
	if err != nil {
		return Page{}, err
	}
	for i := range page.Items {
		s.decorate(&page.Items[i], cfg)
	}
	return page, nil
}

func fetch(ctx context.Context, tx pgx.Tx, where string, args []any, tail string) ([]Ticket, error) {
	rows, err := tx.Query(ctx, `SELECT `+columns+` FROM tickets t WHERE `+where+tail, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ticket{}
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// slaStates computes the SLA state of the open tickets that match, reading
// only the columns and the pause history the computation needs.
func (s *Service) slaStates(ctx context.Context, tx pgx.Tx, cfg Config, where string, args []any) ([]slaRow, error) {
	rows, err := tx.Query(ctx, `SELECT t.id, t.priority, t.created_at, t.updated_at FROM tickets t WHERE `+where+` AND `+viewSQL["open"], args...)
	if err != nil {
		return nil, err
	}
	out := []slaRow{}
	idx := map[string]int{}
	for rows.Next() {
		var r slaRow
		var prio int16
		if err := rows.Scan(&r.t.ID, &prio, &r.t.CreatedAt, &r.updated); err != nil {
			rows.Close()
			return nil, err
		}
		r.t.Priority = int(prio)
		idx[r.t.ID] = len(out)
		out = append(out, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	// Only tickets that were ever pending have pauses; the rest need no history.
	ev, err := tx.Query(ctx, `SELECT e.ticket_id, e.status, e.at FROM ticket_status_events e
		WHERE e.ticket_id IN (SELECT ticket_id FROM ticket_status_events p JOIN tickets t ON t.id = p.ticket_id
			WHERE p.status = 'pending' AND `+where+` AND `+viewSQL["open"]+`)
		ORDER BY e.at, e.id`, args...)
	if err != nil {
		return nil, err
	}
	for ev.Next() {
		var id string
		var e StatusEvent
		if err := ev.Scan(&id, &e.Status, &e.At); err != nil {
			ev.Close()
			return nil, err
		}
		if i, ok := idx[id]; ok {
			out[i].t.History = append(out[i].t.History, e)
		}
	}
	ev.Close()
	if err := ev.Err(); err != nil {
		return nil, err
	}
	now := s.Now()
	for i := range out {
		out[i].state = slaState(cfg, &out[i].t, now)
	}
	return out, nil
}

func slaState(cfg Config, t *Ticket, now time.Time) string {
	return string(sla.Evaluate(cfg.Calendar, slaInput(cfg, t), now).State)
}

func sortRows(rs []slaRow, by string) {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		switch by {
		case "oldest":
			return a.t.CreatedAt.Before(b.t.CreatedAt)
		case "updated":
			return a.updated.After(b.updated)
		case "priority":
			if a.t.Priority != b.t.Priority {
				return a.t.Priority < b.t.Priority
			}
		}
		return a.t.CreatedAt.After(b.t.CreatedAt)
	})
}
