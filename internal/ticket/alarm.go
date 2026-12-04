package ticket

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Alarm is a notice of a monitoring system: a check that went wrong
// (firing) or came back (resolved). The same key names the same problem
// across notices.
type Alarm struct {
	Key         string `json:"key"`
	State       string `json:"state"` // firing or resolved
	Title       string `json:"title"`
	Description string `json:"description"`
	// Severity is critical, warning or info; it sets impact and urgency.
	Severity string `json:"severity"`
	Service  string `json:"service"`
	CI       string `json:"ci"`
	// Source names the monitoring system, e.g. Zabbix or Prometheus.
	Source string `json:"source"`
}

// AlarmResult tells what an alarm did.
type AlarmResult struct {
	// Action is opened, repeated, recovered or ignored.
	Action    string `json:"action"`
	TicketID  string `json:"ticketId,omitempty"`
	TicketKey string `json:"ticketKey,omitempty"`
	// Resolved is set when a recovery also resolved the ticket.
	Resolved bool `json:"resolved,omitempty"`
}

func (a *Alarm) normalize() error {
	a.Key = strings.TrimSpace(a.Key)
	a.Title = strings.TrimSpace(a.Title)
	a.Source = strings.TrimSpace(a.Source)
	if a.Key == "" {
		a.Key = strings.ToLower(a.Source + "|" + a.CI + "|" + a.Title)
	}
	if len(a.Key) > 300 {
		a.Key = a.Key[:300]
	}
	if a.Title == "" || len([]rune(a.Title)) > 250 {
		return ValidationError{"il titolo dell'allarme è obbligatorio (massimo 250 caratteri)"}
	}
	switch strings.ToLower(strings.TrimSpace(a.State)) {
	case "", "firing", "problem", "alert", "critical", "down":
		a.State = "firing"
	case "resolved", "ok", "recovery", "up", "cleared":
		a.State = "resolved"
	default:
		return ValidationError{"stato dell'allarme non valido: usa firing o resolved"}
	}
	switch strings.ToLower(strings.TrimSpace(a.Severity)) {
	case "critical", "disaster", "high", "page", "error":
		a.Severity = "critical"
	case "", "warning", "average", "major", "minor", "warn":
		a.Severity = "warning"
	default:
		a.Severity = "info"
	}
	if len(a.Description) > 8000 {
		a.Description = a.Description[:8000]
	}
	if a.Source == "" {
		a.Source = "Monitoraggio"
	}
	if len([]rune(a.Source)) > 60 {
		a.Source = string([]rune(a.Source)[:60])
	}
	return nil
}

func (a Alarm) fields() map[string]string {
	level := map[string]string{"critical": "1", "warning": "2", "info": "3"}[a.Severity]
	f := map[string]string{"channel": "event", "impact": level, "urgency": level}
	if s := strings.TrimSpace(a.Service); s != "" && len([]rune(s)) <= 300 {
		f["service"] = s
	}
	if c := strings.TrimSpace(a.CI); c != "" && len([]rune(c)) <= 300 {
		f["ci"] = c
	}
	return f
}

// RaiseAlarm turns a monitoring notice into tickets: the first firing
// opens an incident, the repeats add a note to it, the recovery adds a
// note and resolves it when its workflow allows.
func (s *Service) RaiseAlarm(ctx context.Context, tenantID string, a Alarm) (AlarmResult, error) {
	if err := a.normalize(); err != nil {
		return AlarmResult{}, err
	}
	var ticketID, status, last string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT a.ticket_id, t.status, a.state FROM alarm_tickets a JOIN tickets t ON t.id = a.ticket_id WHERE a.alarm_key = $1`, a.Key).Scan(&ticketID, &status, &last)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	if err != nil {
		return AlarmResult{}, err
	}
	live := ticketID != "" && status != "resolved" && status != "closed"
	actor := a.Source
	if a.State == "resolved" {
		if !live || last == "resolved" {
			// Nothing open, or the recovery was already told.
			return AlarmResult{Action: "ignored", TicketID: ticketID}, nil
		}
		note := fmt.Sprintf("Allarme rientrato: %s segnala che %q è tornato alla normalità.", a.Source, a.Title)
		if _, err := s.AddComment(ctx, tenantID, actor, ticketID, CommentInput{Kind: "note", Body: note, Channel: "event"}); err != nil {
			return AlarmResult{}, err
		}
		res := AlarmResult{Action: "recovered", TicketID: ticketID}
		t, err := s.resolveByRoute(ctx, tenantID, actor, ticketID, a.Source)
		if err == nil {
			res.Resolved = true
		} else if t, err = s.Get(ctx, tenantID, ticketID); err != nil {
			return AlarmResult{}, err
		}
		res.TicketKey = t.Key
		_ = s.setAlarm(ctx, tenantID, a.Key, ticketID, "resolved", false)
		return res, nil
	}
	if live {
		body := fmt.Sprintf("L'allarme si è ripetuto (%s, gravità %s).", a.Source, a.Severity)
		if d := strings.TrimSpace(a.Description); d != "" {
			body += "\n\n" + d
		}
		t, err := s.AddComment(ctx, tenantID, actor, ticketID, CommentInput{Kind: "note", Body: body, Channel: "event"})
		if err != nil {
			return AlarmResult{}, err
		}
		if err := s.setAlarm(ctx, tenantID, a.Key, ticketID, "firing", true); err != nil {
			return AlarmResult{}, err
		}
		return AlarmResult{Action: "repeated", TicketID: t.ID, TicketKey: t.Key}, nil
	}
	desc := strings.TrimSpace(a.Description)
	if desc == "" {
		desc = "Allarme ricevuto da " + a.Source + "."
	}
	t, err := s.Create(ctx, tenantID, actor, CreateInput{Type: TypeIncident, Title: a.Title, Description: desc,
		Requester: a.Source, Category: "Monitoraggio", Fields: a.fields(), Channel: "event"})
	if err != nil {
		return AlarmResult{}, err
	}
	if err := s.setAlarm(ctx, tenantID, a.Key, t.ID, "firing", false); err != nil {
		return AlarmResult{}, err
	}
	return AlarmResult{Action: "opened", TicketID: t.ID, TicketKey: t.Key}, nil
}

// resolveByRoute walks the ticket along the shortest route of its workflow
// to a resolved stage, as the process engine does.
func (s *Service) resolveByRoute(ctx context.Context, tenantID, actor, id, source string) (Ticket, error) {
	t, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return Ticket{}, err
	}
	wf, err := s.TenantWorkflow(ctx, tenantID, t.Type)
	if err != nil {
		return Ticket{}, err
	}
	prev := map[string]string{t.Stage: ""}
	queue := []string{t.Stage}
	goal := ""
	for len(queue) > 0 && goal == "" {
		cur, _ := wf.Stage(queue[0])
		queue = queue[1:]
		for _, n := range cur.Next {
			if _, seen := prev[n]; seen {
				continue
			}
			prev[n] = cur.Key
			if st, _ := wf.Stage(n); st.Status == "resolved" {
				goal = n
				break
			}
			queue = append(queue, n)
		}
	}
	if goal == "" {
		return Ticket{}, ValidationError{"il workflow non ha una strada verso la risoluzione"}
	}
	route := []string{}
	for k := goal; k != t.Stage; k = prev[k] {
		route = append([]string{k}, route...)
	}
	engine := ByEngine(ctx)
	for i, k := range route {
		in := UpdateInput{Stage: &k}
		if i == len(route)-1 {
			in.Fields = map[string]string{"resolutionCode": "solved", "resolution": "Rientrato da solo secondo " + source + "."}
		}
		if t, err = s.Update(engine, tenantID, actor, id, in); err != nil {
			return Ticket{}, err
		}
	}
	return t, nil
}

func (s *Service) setAlarm(ctx context.Context, tenantID, key, ticketID, state string, repeat bool) error {
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO alarm_tickets (tenant_id, alarm_key, ticket_id, state) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, alarm_key) DO UPDATE SET ticket_id = EXCLUDED.ticket_id, state = EXCLUDED.state,
				repeats = CASE WHEN $5 THEN alarm_tickets.repeats + 1 WHEN alarm_tickets.ticket_id = EXCLUDED.ticket_id THEN alarm_tickets.repeats ELSE 0 END,
				updated_at = now()`, tenantID, key, ticketID, state, repeat)
		return err
	})
}
