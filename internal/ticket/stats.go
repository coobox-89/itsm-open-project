package ticket

import (
	"context"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

// Stats is the overview of the service desk, computed over every ticket
// the person may see (not only the latest ones).
type Stats struct {
	Open     int `json:"open"`
	Done     int `json:"done"`
	OK       int `json:"ok"`
	AtRisk   int `json:"atRisk"`
	Breached int `json:"breached"`
	Paused   int `json:"paused"`
	// Compliance is the share of tickets resolved in the last 90 days
	// within their SLA, 0-100; nil when none was resolved.
	Compliance *float64 `json:"compliance"`
	// XLA is the average experience index of the measured tickets.
	XLA        *float64       `json:"xla"`
	ByCategory []CountBy      `json:"byCategory"`
	ByAssignee []CountBy      `json:"byAssignee"`
	ByType     map[string]int `json:"byType"`
	// Urgent are the open tickets closest to (or past) their SLA.
	Urgent []Ticket `json:"urgent"`
}

// CountBy is one bar of a breakdown.
type CountBy struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Stats computes the overview. requesters limits it to the tickets of a
// requester, like the list.
func (s *Service) Stats(ctx context.Context, tenantID string, requesters []string) (Stats, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Stats{}, err
	}
	out := Stats{ByCategory: []CountBy{}, ByAssignee: []CountBy{}, ByType: map[string]int{}, Urgent: []Ticket{}}
	where, args := Query{Requesters: requesters}.where()
	now := s.Now()
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		// Open tickets with their SLA, and the resolved ones of the last 90 days.
		rows, err := tx.Query(ctx, `SELECT t.id, t.type, t.priority, t.category, t.assignee, t.status, t.created_at, t.resolved_at, t.organization
			FROM tickets t WHERE `+where+` AND (t.status NOT IN ('resolved', 'closed') OR t.resolved_at > $`+strconv.Itoa(len(args)+1)+`)`,
			append(args, now.AddDate(0, 0, -90))...)
		if err != nil {
			return err
		}
		type row struct {
			t    Ticket
			open bool
		}
		list := []row{}
		idx := map[string]int{}
		for rows.Next() {
			var r row
			var prio int16
			if err := rows.Scan(&r.t.ID, &r.t.Type, &prio, &r.t.Category, &r.t.Assignee, &r.t.Status, &r.t.CreatedAt, &r.t.ResolvedAt, &r.t.Organization); err != nil {
				rows.Close()
				return err
			}
			r.t.Priority = int(prio)
			r.open = r.t.Status != "resolved" && r.t.Status != "closed"
			idx[r.t.ID] = len(list)
			list = append(list, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		ids := make([]string, 0, len(list))
		for _, r := range list {
			ids = append(ids, r.t.ID)
		}
		// Pauses: only the tickets that were ever pending need their history.
		ev, err := tx.Query(ctx, `SELECT e.ticket_id, e.status, e.at FROM ticket_status_events e
			WHERE e.ticket_id = ANY($1::uuid[]) AND e.ticket_id IN (SELECT ticket_id FROM ticket_status_events WHERE status = 'pending')
			ORDER BY e.at, e.id`, ids)
		if err != nil {
			return err
		}
		for ev.Next() {
			var id string
			var e StatusEvent
			if err := ev.Scan(&id, &e.Status, &e.At); err != nil {
				ev.Close()
				return err
			}
			list[idx[id]].t.History = append(list[idx[id]].t.History, e)
		}
		ev.Close()
		if err := ev.Err(); err != nil {
			return err
		}

		cats, owners := map[string]int{}, map[string]int{}
		type urgent struct {
			id      string
			percent int
		}
		var urg []urgent
		met, resolved := 0, 0
		for _, r := range list {
			st := cfg.evaluate(&r.t, now)
			if !r.open {
				resolved++
				if st.State == sla.StateMet {
					met++
				}
				continue
			}
			out.Open++
			out.ByType[r.t.Type]++
			cats[r.t.Category]++
			if r.t.Assignee != "" {
				owners[r.t.Assignee]++
			}
			switch st.State {
			case sla.StateAtRisk:
				out.AtRisk++
			case sla.StateBreached:
				out.Breached++
			case sla.StatePaused:
				out.Paused++
			default:
				out.OK++
			}
			urg = append(urg, urgent{r.t.ID, st.Percent})
		}
		if resolved > 0 {
			c := float64(met) * 100 / float64(resolved)
			out.Compliance = &c
		}
		out.ByCategory, out.ByAssignee = counts(cats), counts(owners)
		sort.SliceStable(urg, func(i, j int) bool { return urg[i].percent > urg[j].percent })
		if len(urg) > 5 {
			urg = urg[:5]
		}

		if err := tx.QueryRow(ctx, `SELECT count(*) FROM tickets t WHERE `+where+` AND t.status IN ('resolved', 'closed')`, args...).Scan(&out.Done); err != nil {
			return err
		}

		// Experience index: every ticket with at least one signal.
		xr, err := tx.Query(ctx, `SELECT t.sentiment, t.reopened, x.csat, x.ces FROM tickets t
			LEFT JOIN xla_responses x ON x.ticket_id = t.id
			WHERE `+where+` AND (t.sentiment IS NOT NULL OR x.ticket_id IS NOT NULL)`, args...)
		if err != nil {
			return err
		}
		sum, n := 0.0, 0
		for xr.Next() {
			var sent *float32
			var reopened int
			var csat, ces *int16
			if err := xr.Scan(&sent, &reopened, &csat, &ces); err != nil {
				xr.Close()
				return err
			}
			sig := xla.Signals{Reopened: reopened}
			if sent != nil {
				v := float64(*sent)
				sig.Sentiment = &v
			}
			if csat != nil {
				v := int(*csat)
				sig.CSAT = &v
			}
			if ces != nil {
				v := int(*ces)
				sig.CES = &v
			}
			if r := xla.Score(sig, cfg.Weights, cfg.Thresholds); r.Score != nil {
				sum += *r.Score
				n++
			}
		}
		xr.Close()
		if err := xr.Err(); err != nil {
			return err
		}
		if n > 0 {
			avg := sum / float64(n)
			out.XLA = &avg
		}

		if len(urg) == 0 {
			return nil
		}
		uids := make([]string, len(urg))
		for i, u := range urg {
			uids[i] = u.id
		}
		out.Urgent, err = fetch(ctx, tx, `t.id = ANY($1::uuid[])`, []any{uids}, "")
		if err != nil {
			return err
		}
		order := map[string]int{}
		for i, id := range uids {
			order[id] = i
		}
		sort.Slice(out.Urgent, func(i, j int) bool { return order[out.Urgent[i].ID] < order[out.Urgent[j].ID] })
		return s.loadDetails(ctx, tx, out.Urgent)
	})
	if err != nil {
		return Stats{}, err
	}
	for i := range out.Urgent {
		s.decorate(&out.Urgent[i], cfg)
	}
	return out, nil
}

func counts(m map[string]int) []CountBy {
	out := make([]CountBy, 0, len(m))
	for k, v := range m {
		out = append(out, CountBy{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	return out
}
