package automation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/mail"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrNotFound is returned when an automation, run or approval does not exist.
var ErrNotFound = errors.New("not found")

// Service stores automations and runs them on ticket events.
type Service struct {
	Pool    *pgxpool.Pool
	Tickets *ticket.Service
	// Mailer sends email; nil keeps every message in the outbox only.
	Mailer mail.Sender
	// PublicURL is the address people open from links in emails.
	PublicURL string
	Now       func() time.Time
	// Async runs email delivery; nil delivers inline (tests).
	Async func(func())
	// Mutes, when set, says which built-in emails a tenant switched off.
	Mutes func(ctx context.Context, tenantID string) Mutes
}

// Automation is a saved workflow.
type Automation struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Graph     Graph     `json:"graph"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Runs      int       `json:"runs"`
	Waiting   int       `json:"waiting"`
}

// LogEntry is one step of a run.
type LogEntry struct {
	At      time.Time `json:"at"`
	Node    string    `json:"node"`
	Label   string    `json:"label"`
	OK      bool      `json:"ok"`
	Message string    `json:"message"`
}

// Run is one execution of an automation on a ticket.
type Run struct {
	ID           string     `json:"id"`
	AutomationID string     `json:"automationId"`
	Automation   string     `json:"automation"`
	TicketID     string     `json:"ticketId"`
	TicketKey    string     `json:"ticketKey"`
	Status       string     `json:"status"`
	Node         string     `json:"node"`
	Log          []LogEntry `json:"log"`
	StartedAt    time.Time  `json:"startedAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// List returns the tenant's automations with how often they ran.
func (s *Service) List(ctx context.Context, tenantID string) ([]Automation, error) {
	out := []Automation{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.name, a.enabled, a.graph, a.created_at, a.updated_at,
				(SELECT count(*) FROM automation_runs r WHERE r.automation_id = a.id),
				(SELECT count(*) FROM automation_runs r WHERE r.automation_id = a.id AND r.status = 'waiting')
			FROM automations a ORDER BY lower(a.name)`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var a Automation
			var raw []byte
			if err := rows.Scan(&a.ID, &a.Name, &a.Enabled, &raw, &a.CreatedAt, &a.UpdatedAt, &a.Runs, &a.Waiting); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &a.Graph); err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

// Save creates or replaces an automation. An enabled automation must be a
// valid graph; a draft may be saved incomplete.
func (s *Service) Save(ctx context.Context, tenantID, actor string, a Automation) (Automation, error) {
	a.Name = strings.TrimSpace(a.Name)
	if a.Name == "" || len([]rune(a.Name)) > 80 {
		return Automation{}, ValidationError{"il nome è obbligatorio (massimo 80 caratteri)"}
	}
	if a.Graph.Nodes == nil {
		a.Graph.Nodes = []Node{}
	}
	if a.Graph.Edges == nil {
		a.Graph.Edges = []Edge{}
	}
	if a.Enabled {
		if err := a.Graph.Validate(); err != nil {
			return Automation{}, err
		}
	}
	raw, err := json.Marshal(a.Graph)
	if err != nil {
		return Automation{}, err
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if a.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO automations (tenant_id, name, enabled, graph) VALUES ($1, $2, $3, $4)
				RETURNING id, created_at, updated_at`, tenantID, a.Name, a.Enabled, raw).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
		} else {
			if !looksLikeUUID(a.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE automations SET name = $2, enabled = $3, graph = $4, updated_at = now() WHERE id = $1
				RETURNING created_at, updated_at`, a.ID, a.Name, a.Enabled, raw).Scan(&a.CreatedAt, &a.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return ValidationError{"esiste già un workflow con questo nome"}
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "automation.saved", "automation", a.ID, map[string]any{"name": a.Name, "enabled": a.Enabled, "nodes": len(a.Graph.Nodes)})
	})
	return a, err
}

// Delete removes an automation and its history.
func (s *Service) Delete(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		if err := tx.QueryRow(ctx, `DELETE FROM automations WHERE id = $1 RETURNING name`, id).Scan(&name); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "automation.deleted", "automation", id, map[string]string{"name": name})
	})
}

// Runs returns the latest runs, of one automation or of one ticket.
func (s *Service) Runs(ctx context.Context, tenantID, automationID, ticketID string, limit int) ([]Run, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []Run{}
	if (automationID != "" && !looksLikeUUID(automationID)) || (ticketID != "" && !looksLikeUUID(ticketID)) {
		return out, nil
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.id, coalesce(r.automation_id::text, ''), coalesce(a.name, 'Processo ' || CASE r.process
					WHEN 'request' THEN 'Service request' WHEN 'problem' THEN 'Problem' WHEN 'change' THEN 'Change' ELSE 'Incident' END), r.ticket_id,
				CASE t.type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END || t.number,
				r.status, r.node, r.log, r.started_at, r.updated_at
			FROM automation_runs r LEFT JOIN automations a ON a.id = r.automation_id JOIN tickets t ON t.id = r.ticket_id
			WHERE ($1 = '' OR r.automation_id::text = $1) AND ($2 = '' OR r.ticket_id::text = $2)
			ORDER BY r.started_at DESC LIMIT $3`, automationID, ticketID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r Run
			var raw []byte
			if err := rows.Scan(&r.ID, &r.AutomationID, &r.Automation, &r.TicketID, &r.TicketKey, &r.Status, &r.Node, &raw, &r.StartedAt, &r.UpdatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &r.Log); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// OnTicketEvent starts every enabled automation whose trigger matches.
// Failures are logged on the run, never returned to the person who changed
// the ticket.
func (s *Service) OnTicketEvent(ctx context.Context, tenantID string, ev ticket.Event) {
	if ev.Kind == ticket.EventCreated {
		// A new ticket whose first stage moves on by itself (a catalog
		// request that needs approval) starts its process right away.
		if _, err := s.autoAdvance(ctx, tenantID, ev.Ticket, 0); err != nil {
			slog.Warn("process start", "ticket", ev.Ticket.ID, "err", err)
		}
	}
	list, err := s.List(ctx, tenantID)
	if err != nil {
		slog.Error("automations: load", "err", err)
		return
	}
	for _, a := range list {
		if !a.Enabled || !matches(a.Graph.trigger(), ev) {
			continue
		}
		if err := s.start(ctx, tenantID, a, ev.Ticket); err != nil {
			slog.Error("automation run", "automation", a.ID, "ticket", ev.Ticket.ID, "err", err)
		}
	}
}

func matches(trig Node, ev ticket.Event) bool {
	d := trig.Data
	if d["event"] != ev.Kind {
		return false
	}
	t := ev.Ticket
	if v := d["ticketType"]; v != "" && v != t.Type {
		return false
	}
	if v := d["category"]; v != "" && v != t.Category {
		return false
	}
	if ev.Kind == ticket.EventStageChanged {
		if v := d["stage"]; v != "" && v != t.Stage {
			return false
		}
	}
	if ev.Kind == ticket.EventCommented {
		// Only replies start workflows; "from" narrows to the requester or the service desk.
		if ev.Comment == nil || ev.Comment.Kind != "reply" {
			return false
		}
		switch d["from"] {
		case "requester":
			return ev.FromRequester
		case "agent":
			return !ev.FromRequester
		}
	}
	return true
}

// runState carries a run while it executes.
type runState struct {
	id, tenant string
	auto       Automation
	ticketID   string
	log        []LogEntry
	waiting    bool
	failed     bool
	steps      int
	vars       map[string]string
	// process marks the runs of a ticket type's process.
	process   bool
	lastNode  string
	landError error
	// actor is who asked the process to move the ticket.
	actor string
}

func (s *Service) start(ctx context.Context, tenantID string, a Automation, t ticket.Ticket) error {
	trig := a.Graph.trigger()
	rs := &runState{tenant: tenantID, auto: a, ticketID: t.ID, vars: map[string]string{}}
	rs.add(s, trig, true, "avviato da "+t.Key)
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO automation_runs (tenant_id, automation_id, ticket_id, status, node, started_at, updated_at)
			VALUES ($1, $2, $3, 'running', $4, $5, $5) RETURNING id`, tenantID, a.ID, t.ID, trig.ID, s.now()).Scan(&rs.id)
	})
	if err != nil {
		return err
	}
	s.walk(ctx, rs, trig.ID, "")
	return s.saveRun(ctx, rs, trig.ID)
}

func (rs *runState) add(s *Service, n Node, ok bool, msg string) {
	label := n.Data["label"]
	if label == "" {
		label = nodeName[n.Type]
	}
	rs.log = append(rs.log, LogEntry{At: s.now(), Node: n.ID, Label: label, OK: ok, Message: msg})
	if !ok {
		rs.failed = true
	}
}

var nodeName = map[string]string{
	Trigger: "Avvio", Condition: "Condizione", ApprovalNode: "Approvazione", Email: "Email", Notify: "Notifica",
	SetStage: "Cambia fase", SetField: "Cambia campo", Assign: "Assegna", Note: "Nota",
}

// walk runs the nodes after from, following branch, depth first. An
// approval stops its branch until the approver answers.
func (s *Service) walk(ctx context.Context, rs *runState, from, branch string) {
	for _, n := range rs.auto.Graph.next(from, branch) {
		rs.steps++
		if rs.steps > 200 {
			rs.add(s, n, false, "troppi passaggi: esecuzione interrotta")
			return
		}
		next, stop := s.exec(ctx, rs, n)
		if stop {
			continue
		}
		s.walk(ctx, rs, n.ID, next)
	}
}

func (s *Service) saveRun(ctx context.Context, rs *runState, node string) error {
	status := "done"
	switch {
	case rs.waiting:
		status = "waiting"
	case rs.failed:
		status = "failed"
	}
	raw, err := json.Marshal(rs.log)
	if err != nil {
		return err
	}
	return db.InTenant(ctx, s.Pool, rs.tenant, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE automation_runs SET status = $2, node = $3, log = $4, updated_at = $5 WHERE id = $1`,
			rs.id, status, node, raw, s.now())
		return err
	})
}

func (s *Service) actor(rs *runState) string { return "Workflow " + rs.auto.Name }

// exec runs one node. It returns the branch to follow, or stop when the
// branch ends here (an approval waiting, or an error).
func (s *Service) exec(ctx context.Context, rs *runState, n Node) (branch string, stop bool) {
	quiet := ticket.Quiet(ctx)
	t, err := s.Tickets.Get(quiet, rs.tenant, rs.ticketID)
	if err != nil {
		rs.add(s, n, false, "ticket non trovato")
		return "", true
	}
	d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
	switch n.Type {
	case Condition:
		ok := evaluate(t, d("field"), d("op"), d("value"))
		if ok {
			rs.add(s, n, true, "condizione vera")
			return "yes", false
		}
		rs.add(s, n, true, "condizione falsa")
		return "no", false

	case ApprovalNode:
		// When the process of the ticket is already waiting for an
		// approval, the workflow follows that answer instead of sending
		// the approver a second request for the same ticket.
		if who, err := s.followProcessApproval(ctx, rs, n, t); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		} else if who != "" {
			rs.waiting = true
			rs.add(s, n, true, "il processo ha già chiesto l'approvazione a "+who+": il workflow segue la sua risposta")
			return "", true
		}
		if err := s.askApproval(ctx, rs, n, t); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.waiting = true
		rs.add(s, n, true, "approvazione chiesta a "+d("approverEmail"))
		return "", true

	case Email:
		to, err := s.resolveEmail(ctx, rs.tenant, d("to"), t)
		if err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		status, err := s.sendEmail(ctx, rs.tenant, t.ID, to, render(d("subject"), t, rs.vars, s.PublicURL), render(n.Data["body"], t, rs.vars, s.PublicURL))
		if err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, fmt.Sprintf("email a %s (%s)", to, status))

	case Notify:
		to := d("to")
		if to == "requester" || to == "assignee" {
			addr, err := s.resolveEmail(ctx, rs.tenant, to, t)
			if err != nil {
				rs.add(s, n, false, err.Error())
				return "", true
			}
			to = addr
		}
		if err := s.notify(ctx, rs.tenant, to, render(d("message"), t, rs.vars, s.PublicURL), t.Key+" · "+t.Title, "#/ticket/"+t.ID); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, "notifica a "+to)

	case SetStage:
		stage := d("stage")
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, ticket.UpdateInput{Stage: &stage}); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, "fase: "+stage)

	case SetField:
		in := ticket.UpdateInput{}
		switch d("field") {
		case "priority":
			p, _ := strconv.Atoi(d("value"))
			in.Priority = &p
		case "category":
			c := d("value")
			in.Category = &c
		}
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, in); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, d("field")+": "+d("value"))

	case Assign:
		who := d("assignee")
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, ticket.UpdateInput{Assignee: &who}); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, "assegnato a "+who)

	case Note:
		body := render(n.Data["body"], t, rs.vars, s.PublicURL)
		if _, err := s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: "note", Body: body}); err != nil {
			rs.add(s, n, false, err.Error())
			return "", true
		}
		rs.add(s, n, true, "nota aggiunta")

	case AINode, AIDecision:
		return s.execAI(ctx, rs, n, t)

	default:
		rs.add(s, n, false, "tipo di nodo sconosciuto")
		return "", true
	}
	return "", false
}

func evaluate(t ticket.Ticket, field, op, value string) bool {
	if field == "priority" {
		v, _ := strconv.Atoi(value)
		switch op {
		case "eq":
			return t.Priority == v
		case "neq":
			return t.Priority != v
		case "lte":
			return t.Priority <= v
		case "gte":
			return t.Priority >= v
		}
		return false
	}
	var got string
	switch field {
	case "type":
		got = t.Type
	case "category":
		got = t.Category
	case "requester":
		got = t.Requester
	case "title":
		got = t.Title
	case "stage":
		got = t.Stage
	}
	g, v := strings.ToLower(strings.TrimSpace(got)), strings.ToLower(strings.TrimSpace(value))
	switch op {
	case "eq":
		return g == v
	case "neq":
		return g != v
	case "contains":
		return strings.Contains(g, v)
	}
	return false
}

// render fills {{ticket.key}}, {{ticket.title}}, {{ticket.requester}},
// {{ticket.category}}, {{ticket.priority}}, {{ticket.link}} and the
// approval outcome ({{approval.decision}}, {{approval.comment}},
// {{approval.by}}).
func render(tpl string, t ticket.Ticket, vars map[string]string, base string) string {
	pairs := []string{
		"{{ticket.key}}", t.Key, "{{ticket.title}}", t.Title, "{{ticket.requester}}", t.Requester,
		"{{ticket.category}}", t.Category, "{{ticket.priority}}", "P" + strconv.Itoa(t.Priority),
		"{{ticket.link}}", strings.TrimRight(base, "/") + "/#/ticket/" + t.ID,
	}
	for k, v := range vars {
		pairs = append(pairs, "{{"+k+"}}", v)
	}
	return strings.NewReplacer(pairs...).Replace(tpl)
}

// resolveEmail turns "requester", "assignee" or an address into an address,
// looking names up in the directory.
func (s *Service) resolveEmail(ctx context.Context, tenantID, who string, t ticket.Ticket) (string, error) {
	name := who
	switch who {
	case "requester":
		name = t.Requester
	case "assignee":
		name = t.Assignee
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("il ticket non ha %s", map[string]string{"requester": "un richiedente", "assignee": "un assegnatario"}[who])
	}
	if strings.Contains(name, "@") {
		return name, nil
	}
	var email string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT email FROM people WHERE lower(name) = lower($1) ORDER BY active DESC LIMIT 1`, name).Scan(&email)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("%s non ha un indirizzo email in rubrica", name)
	}
	return email, err
}

func (s *Service) notify(ctx context.Context, tenantID, to, title, body, link string) error {
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO notifications (tenant_id, recipient, title, body, link, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			tenantID, strings.ToLower(strings.TrimSpace(to)), title, body, link, s.now())
		return err
	})
}

// sendEmail records the message and delivers it when a server is
// configured; without one it stays readable in the outbox.
func (s *Service) sendEmail(ctx context.Context, tenantID, ticketID, to, subject, body string) (string, error) {
	status := "stored"
	if s.Mailer != nil {
		status = "queued"
	}
	var id string
	var tid *string
	if ticketID != "" {
		tid = &ticketID
	}
	// The same message about the same ticket to the same person within a few
	// minutes is sent once: a process and a workflow may say the same thing.
	if tid != nil {
		var dup bool
		if err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM outbound_emails WHERE ticket_id = $1 AND lower(recipient) = lower($2)
				AND subject = $3 AND body = $4 AND created_at > $5)`, ticketID, to, subject, body, s.now().Add(-5*time.Minute)).Scan(&dup)
		}); err != nil {
			return "", err
		}
		if dup {
			return "già inviata poco fa", nil
		}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO outbound_emails (tenant_id, ticket_id, recipient, subject, body, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, tenantID, tid, to, subject, body, status, s.now()).Scan(&id)
	})
	if err != nil || s.Mailer == nil {
		return "nella posta in uscita", err
	}
	deliver := func() {
		bg := context.Background()
		err := s.Mailer.Send(to, subject, body)
		st, msg := "sent", ""
		if err != nil {
			st, msg = "failed", err.Error()
			slog.Warn("email not sent", "to", to, "err", err)
		}
		_ = db.InTenant(bg, s.Pool, tenantID, func(tx pgx.Tx) error {
			_, err := tx.Exec(bg, `UPDATE outbound_emails SET status = $2, error = $3, attempts = attempts + 1,
				sent_at = CASE WHEN $2 = 'sent' THEN now() END WHERE id = $1`, id, st, msg)
			return err
		})
	}
	if s.Async != nil {
		s.Async(deliver)
		return "in invio", nil
	}
	deliver()
	return "inviata", nil
}

// RetryEmails delivers again, up to five times in two days, the emails that
// failed, and the ones left queued by a restart.
func (s *Service) RetryEmails(ctx context.Context, tenantID string) (int, error) {
	if s.Mailer == nil {
		return 0, nil
	}
	type msg struct{ id, to, subject, body string }
	var list []msg
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, recipient, subject, body FROM outbound_emails
			WHERE attempts < 5 AND created_at > $1 AND (status = 'failed' OR (status = 'queued' AND created_at < $2))
			ORDER BY created_at LIMIT 50`, s.now().Add(-48*time.Hour), s.now().Add(-10*time.Minute))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m msg
			if err := rows.Scan(&m.id, &m.to, &m.subject, &m.body); err != nil {
				return err
			}
			list = append(list, m)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	for _, m := range list {
		st, txt := "sent", ""
		if err := s.Mailer.Send(m.to, m.subject, m.body); err != nil {
			st, txt = "failed", err.Error()
		}
		if err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `UPDATE outbound_emails SET status = $2, error = $3, attempts = attempts + 1,
				sent_at = CASE WHEN $2 = 'sent' THEN now() END WHERE id = $1`, m.id, st, txt)
			return err
		}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// SendEmail records a message of the platform (not tied to a ticket when
// ticketID is empty) and delivers it like the emails of the workflows.
func (s *Service) SendEmail(ctx context.Context, tenantID, ticketID, to, subject, body string) (string, error) {
	return s.sendEmail(ctx, tenantID, ticketID, to, subject, body)
}

func newToken() (string, string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	secret := hex.EncodeToString(b)
	sum := sha256.Sum256([]byte(secret))
	return secret, hex.EncodeToString(sum[:]), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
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

// RunIdle starts the workflows triggered by inactivity: every open ticket
// matching the trigger, untouched for its hours, starts the workflow once
// for each period of silence (a new run needs a new change first).
func (s *Service) RunIdle(ctx context.Context, tenantID string) (int, error) {
	list, err := s.List(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	started := 0
	for _, a := range list {
		trig := a.Graph.trigger()
		if !a.Enabled || trig.Data["event"] != EventIdle {
			continue
		}
		hours, err := strconv.Atoi(strings.TrimSpace(trig.Data["hours"]))
		if err != nil || hours < 1 {
			continue
		}
		d := func(k string) string { return strings.TrimSpace(trig.Data[k]) }
		var ids []string
		err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT t.id FROM tickets t
				WHERE t.status NOT IN ('resolved', 'closed') AND t.updated_at < $2
				AND ($3 = '' OR t.type = $3) AND ($4 = '' OR t.category = $4) AND ($5 = '' OR t.stage = $5)
				AND NOT EXISTS (SELECT 1 FROM automation_runs r WHERE r.automation_id = $1 AND r.ticket_id = t.id AND r.started_at >= t.updated_at)
				ORDER BY t.updated_at LIMIT 100`,
				a.ID, s.now().Add(-time.Duration(hours)*time.Hour), d("ticketType"), d("category"), d("stage"))
			if err != nil {
				return err
			}
			ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
		if err != nil {
			return started, err
		}
		for _, id := range ids {
			t, err := s.Tickets.Get(ctx, tenantID, id)
			if err != nil {
				return started, err
			}
			if err := s.start(ctx, tenantID, a, t); err != nil {
				slog.Error("idle automation", "automation", a.ID, "ticket", t.Key, "err", err)
				continue
			}
			started++
		}
	}
	return started, nil
}
