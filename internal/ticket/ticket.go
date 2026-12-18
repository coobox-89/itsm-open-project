// Package ticket implements the ticket domain: storage, status changes and
// the SLA/XLA views computed from them.
package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

// ErrNotFound is returned when a ticket does not exist in the current tenant.
var ErrNotFound = errors.New("ticket not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Statuses that are valid for a ticket. "pending" pauses the SLA clock.
var validStatus = map[string]bool{"new": true, "in_progress": true, "pending": true, "resolved": true, "closed": true}

// ErrTransition is returned when the workflow does not allow a move.
func errTransition(w Workflow, from, to string) error {
	a, _ := w.Stage(from)
	b, ok := w.Stage(to)
	if !ok {
		return ValidationError{fmt.Sprintf("la fase %q non esiste nel workflow %s", to, w.Label)}
	}
	return ValidationError{fmt.Sprintf("il workflow %s non consente di passare da %s a %s", w.Label, a.Label, b.Label)}
}

// Ticket is the API representation, with computed SLA and XLA.
type Ticket struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Type        string        `json:"type"`
	Title       string        `json:"title"`
	Description string        `json:"description"`
	Requester   string        `json:"requester"`
	Category    string        `json:"category"`
	Priority    int           `json:"priority"`
	Status      string        `json:"status"`
	Stage       string        `json:"stage"`
	Assignee    string        `json:"assignee"`
	Reopened    int           `json:"reopened"`
	CreatedAt   time.Time     `json:"createdAt"`
	UpdatedAt   time.Time     `json:"updatedAt"`
	ResolvedAt  *time.Time    `json:"resolvedAt,omitempty"`
	SLA         sla.Status    `json:"sla"`
	XLA         xla.Result    `json:"xla"`
	Survey      *Survey       `json:"survey,omitempty"`
	History     []StatusEvent `json:"history"`
	Comments    []Comment     `json:"comments,omitempty"`
	// Swarm lists the experts working the ticket with its owner.
	Swarm []string `json:"swarm"`
	// Fields holds the ITIL fields of the ticket type (impact, urgency,
	// root cause, rollback plan...), as text.
	Fields map[string]string `json:"fields"`
	// Organization is the customer company the ticket belongs to.
	Organization string `json:"organization"`
	// SLAPlan names the plan of the company's contract the SLA follows.
	SLAPlan string   `json:"slaPlan,omitempty"`
	Tags    []string `json:"tags"`
	// Channel is where the ticket came from: "web" or "email".
	Channel string `json:"channel"`
	// MergedInto is the key of the ticket this duplicate was merged into.
	MergedInto string `json:"mergedInto,omitempty"`
	// Links are the tickets linked to this one (detail only).
	Links []Link `json:"links,omitempty"`
	// Attachments are the files of the ticket that belong to no message
	// (detail only); the files of a message are on the message.
	Attachments []Attachment `json:"attachments,omitempty"`
	// TimeSpent is the time worked on the ticket, in minutes (detail only).
	TimeSpent int `json:"timeSpent"`
	// Followers hear about every change; Checklist are the steps to do
	// (detail only).
	Followers []string        `json:"followers,omitempty"`
	Checklist []ChecklistItem `json:"checklist,omitempty"`

	sentiment *float64
}

// Survey is the experience feedback left by the requester.
type Survey struct {
	CSAT    *int   `json:"csat,omitempty"`
	CES     *int   `json:"ces,omitempty"`
	Comment string `json:"comment"`
}

// StatusEvent is one step of the ticket's status history.
type StatusEvent struct {
	Status string `json:"status"`
	Stage  string `json:"stage,omitempty"`
	// Label names the stage as it was when the ticket entered it, also
	// when the workflow model changed afterwards.
	Label string    `json:"label,omitempty"`
	At    time.Time `json:"at"`
}

// Config is the tenant configuration used to compute SLA and XLA.
type Config struct {
	Calendar   sla.Calendar
	Policy     sla.Policy
	Weights    xla.Weights
	Thresholds xla.Thresholds
	// Mode is the workflow model: ModeITIL (default) or ModeSwarming.
	Mode string
	// Processes are the processes the tenant drew for this mode, by type;
	// the other types follow the ready ones.
	Processes map[string]ProcessGraph
	// Plans are the SLA plans of the customer companies, by lowercase
	// company name: their tickets are measured on the plan's calendar.
	Plans map[string]Plan
	// Custom are the tenant's own ticket fields.
	Custom []CustomField
}

// Plan is the SLA of a contract: its calendar and targets.
type Plan struct {
	Name     string
	Calendar sla.Calendar
	Policy   sla.Policy
}

// clock returns the calendar and targets a ticket is measured on and the
// name of the plan, empty for the general one.
func (c Config) clock(t *Ticket) (sla.Calendar, sla.Policy, string) {
	if p, ok := c.Plans[strings.ToLower(t.Organization)]; ok && t.Organization != "" {
		return p.Calendar, p.Policy, p.Name
	}
	return c.Calendar, c.Policy, ""
}

func (c Config) workflow(typ string) Workflow {
	return withCustom(compileFor(typ, c.Mode, c.Processes), c.Custom, typ)
}

// Service is the ticket application service.
type Service struct {
	Pool     *pgxpool.Pool
	Calendar sla.Calendar
	Policy   sla.Policy
	AI       *ai.Gateway
	Now      func() time.Time
	// Settings, when set, returns the tenant's own configuration; otherwise
	// Calendar, Policy and the default XLA weights are used.
	Settings func(ctx context.Context, tenantID string) (Config, error)
	// Provider, when set, returns the AI provider the tenant connected with
	// its own key; nil falls back to the installation default in AI.
	Provider func(ctx context.Context, tenantID string) (ai.Provider, error)
	// Events, when set, hears about new tickets and stage changes once they
	// are committed. Changes made under Quiet(ctx) are not reported, so an
	// automation that moves a ticket does not start other automations.
	Events func(ctx context.Context, tenantID string, ev Event)
	// Notify, when set, hears every event, also the ones made under Quiet:
	// people are told about a ticket assigned to them whoever assigned it.
	Notify func(ctx context.Context, tenantID string, ev Event)
}

// Event is something that happened to a ticket.
type Event struct {
	Kind   string // one of the Event* constants
	Ticket Ticket
	From   string // the previous stage (EventStageChanged) or assignee (EventAssigned)
	// Actor is who made the change.
	Actor string
	// Comment is the message added, for EventCommented.
	Comment *Comment
	// FromRequester marks a comment written by the requester.
	FromRequester bool
	// Mentions are the people named with @ in the comment.
	Mentions []string
}

// Ticket events.
const (
	EventCreated      = "created"
	EventStageChanged = "stage_changed"
	EventAssigned     = "assigned"
	EventCommented    = "commented"
	EventSLABreached  = "sla_breached"
	EventSLAAtRisk    = "sla_at_risk"
)

// RaiseSLA marks a ticket as breached or at risk once and tells people and
// workflows about it. It reports whether the event was raised now.
func (s *Service) RaiseSLA(ctx context.Context, tenantID string, t Ticket, kind string) (bool, error) {
	col := "sla_breached_at"
	if kind == EventSLAAtRisk {
		col = "sla_warned_at"
	}
	raised := false
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE tickets SET `+col+` = now() WHERE id = $1 AND `+col+` IS NULL`, t.ID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		raised = true
		action := "sla.breached"
		if kind == EventSLAAtRisk {
			action = "sla.at_risk"
		}
		return db.Audit(ctx, tx, tenantID, "system", action, "ticket", t.ID, map[string]any{"key": t.Key, "priority": t.Priority})
	})
	if err != nil || !raised {
		return false, err
	}
	s.emit(ctx, tenantID, Event{Kind: kind, Ticket: t, Actor: "SLA"})
	return true, nil
}

type quietKey struct{}

// Quiet marks changes that must not raise events.
func Quiet(ctx context.Context) context.Context { return context.WithValue(ctx, quietKey{}, true) }

type engineKey struct{}

// ByEngine marks moves made by the process engine, which checked the
// stage requirements on the whole route already.
func ByEngine(ctx context.Context) context.Context { return context.WithValue(ctx, engineKey{}, true) }

func (s *Service) emit(ctx context.Context, tenantID string, ev Event) {
	if s.Notify != nil {
		s.Notify(ctx, tenantID, ev)
	}
	if s.Events != nil && ctx.Value(quietKey{}) == nil {
		s.Events(ctx, tenantID, ev)
	}
}

func (s *Service) config(ctx context.Context, tenantID string) (Config, error) {
	cfg := Config{Calendar: s.Calendar, Policy: s.Policy, Weights: xla.DefaultWeights(), Thresholds: xla.DefaultThresholds()}
	if s.Settings != nil {
		var err error
		if cfg, err = s.Settings(ctx, tenantID); err != nil {
			return Config{}, err
		}
	}
	if !ValidMode(cfg.Mode) {
		cfg.Mode = ModeITIL
	}
	procs, err := s.loadProcesses(ctx, tenantID, cfg.Mode)
	if err != nil {
		return Config{}, err
	}
	cfg.Processes = procs
	if cfg.Custom, err = s.activeCustomFields(ctx, tenantID); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// CreateInput is the payload to open a ticket.
type CreateInput struct {
	Type        string `json:"type"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Requester   string `json:"requester"`
	Category    string `json:"category"`
	Priority    int    `json:"priority"`
	Assignee    string `json:"assignee"`
	// Fields are the ITIL fields of the type, e.g. impact and urgency.
	Fields map[string]string `json:"fields"`
	// Organization is the customer company; empty takes the company of
	// the requester (from the directory, or from the domain of the address).
	Organization string   `json:"organization"`
	Tags         []string `json:"tags"`
	// Channel is set by the server: "email" for tickets opened by a message.
	Channel string `json:"-"`
	// Files are attached to the new ticket (the files of an email).
	Files []File `json:"-"`
}

func (in *CreateInput) normalize(custom []CustomField) error {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || len(in.Title) > 300 {
		return ValidationError{"il titolo è obbligatorio (massimo 300 caratteri)"}
	}
	if in.Type == "" {
		in.Type = "incident"
	}
	if in.Type == "service_request" {
		in.Type = TypeRequest
	}
	if _, ok := typePrefix[in.Type]; !ok {
		return ValidationError{"tipo non valido: usa incident, request, problem o change"}
	}
	fields, err := MergeFields(in.Type, nil, in.Fields, customDefs(custom, in.Type)...)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for k := range fields {
		changed[k] = true
	}
	if p := derive(in.Type, fields, changed); p > 0 {
		in.Priority = p
	}
	in.Fields = fields
	if in.Priority == 0 {
		in.Priority = 3
	}
	if in.Priority < 1 || in.Priority > 4 {
		return ValidationError{"la priorità va da 1 a 4"}
	}
	if in.Category == "" {
		in.Category = "Altro"
	}
	in.Organization = strings.TrimSpace(in.Organization)
	tags, err := NormalizeTags(in.Tags)
	if err != nil {
		return err
	}
	in.Tags = tags
	if in.Channel == "" {
		in.Channel = "web"
	}
	return nil
}

const columns = `id, number, type, title, description, requester, category, priority, status, stage, assignee,
	reopened, sentiment, created_at, updated_at, resolved_at, fields, organization, tags, channel, merged_into`

func scan(row pgx.Row) (Ticket, error) {
	var t Ticket
	var number int64
	var sentiment *float32
	var fields []byte
	err := row.Scan(&t.ID, &number, &t.Type, &t.Title, &t.Description, &t.Requester, &t.Category,
		&t.Priority, &t.Status, &t.Stage, &t.Assignee, &t.Reopened, &sentiment, &t.CreatedAt, &t.UpdatedAt, &t.ResolvedAt, &fields,
		&t.Organization, &t.Tags, &t.Channel, &t.MergedInto)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	t.Fields = map[string]string{}
	if len(fields) > 0 {
		if err := json.Unmarshal(fields, &t.Fields); err != nil {
			return t, err
		}
	}
	t.Key = fmt.Sprintf("%s-%d", typePrefix[t.Type], number)
	if sentiment != nil {
		v := float64(*sentiment)
		t.sentiment = &v
	}
	return t, err
}

// Create opens a ticket and records its first status.
func (s *Service) Create(ctx context.Context, tenantID, actor string, in CreateInput) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	if err := in.normalize(cfg.Custom); err != nil {
		return Ticket{}, err
	}
	var t Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		first := cfg.workflow(in.Type).Initial()
		raw, err := json.Marshal(in.Fields)
		if err != nil {
			return err
		}
		if in.Organization == "" {
			if in.Organization, err = organizationOf(ctx, tx, in.Requester); err != nil {
				return err
			}
		}
		t, err = scan(tx.QueryRow(ctx, `INSERT INTO tickets (tenant_id, type, title, description, requester, category, priority, assignee, status, stage, fields,
				organization, tags, channel, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $13, $14, $15, $12, $12) RETURNING `+columns,
			tenantID, in.Type, in.Title, in.Description, in.Requester, in.Category, in.Priority, strings.TrimSpace(in.Assignee), first.Status, first.Key, raw, s.Now(),
			in.Organization, in.Tags, in.Channel))
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, stage, at) VALUES ($1, $2, $3, $4, $5)`,
			tenantID, t.ID, first.Status, first.Key, t.CreatedAt); err != nil {
			return err
		}
		for _, f := range in.Files {
			if _, err := insertFile(ctx, tx, tenantID, t.ID, nil, actor, false, f); err != nil {
				return err
			}
		}
		if err := autoChecklists(ctx, tx, tenantID, t); err != nil {
			return err
		}
		t.History = []StatusEvent{{Status: first.Status, Stage: first.Key, At: t.CreatedAt}}
		t.Swarm = []string{}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.created", "ticket", t.ID, map[string]any{"title": t.Title, "priority": t.Priority})
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	s.emit(ctx, tenantID, Event{Kind: EventCreated, Ticket: t, Actor: actor})
	return t, nil
}

// List returns the most recent tickets of the tenant, in every status.
func (s *Service) List(ctx context.Context, tenantID string, limit int) ([]Ticket, error) {
	p, err := s.Search(ctx, tenantID, Query{View: "all", Limit: limit})
	return p.Items, err
}

// Get returns one ticket.
func (s *Service) Get(ctx context.Context, tenantID, id string) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	var t Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		// A ticket opens by its id or by its code, such as INC-12.
		if !looksLikeUUID(id) && keyRe.MatchString(id) {
			t, err = byKey(ctx, tx, id)
		} else {
			t, err = getTx(ctx, tx, id)
		}
		if err != nil {
			return err
		}
		list := []Ticket{t}
		if err := s.loadDetails(ctx, tx, list); err != nil {
			return err
		}
		t = list[0]
		return loadFull(ctx, tx, &t)
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	return t, nil
}

func getTx(ctx context.Context, tx pgx.Tx, id string) (Ticket, error) {
	if !looksLikeUUID(id) {
		return Ticket{}, ErrNotFound
	}
	return scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM tickets WHERE id = $1`, id))
}

// UpdateInput changes the workflow stage, priority, category or owner.
// Status is accepted for clients that only know the lifecycle: it moves the
// ticket to the first stage the workflow allows with that status.
type UpdateInput struct {
	Stage    *string `json:"stage"`
	Status   *string `json:"status"`
	Priority *int    `json:"priority"`
	Category *string `json:"category"`
	Assignee *string `json:"assignee"`
	// Fields changes ITIL fields; an empty value clears one.
	Fields map[string]string `json:"fields"`
	// Take records that the actor takes charge of the ticket, and assigns
	// it to them when nobody has it.
	Take bool `json:"take"`
	// Answers are the replies to the yes/no questions met on the way to
	// the new stage, by decision block.
	Answers map[string]string `json:"answers,omitempty"`
	// Organization moves the ticket to another customer company.
	Organization *string `json:"organization,omitempty"`
	// Tags replaces the tags; AddTags adds to them (macros, mail filters).
	Tags    *[]string `json:"tags,omitempty"`
	AddTags []string  `json:"addTags,omitempty"`
}

// Update applies changes and records status transitions.
func (s *Service) Update(ctx context.Context, tenantID, actor, id string, in UpdateInput) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	if in.Status != nil && !validStatus[*in.Status] {
		return Ticket{}, ValidationError{"stato non valido"}
	}
	if in.Priority != nil && (*in.Priority < 1 || *in.Priority > 4) {
		return Ticket{}, ValidationError{"la priorità va da 1 a 4"}
	}
	var t Ticket
	var moved, assigned *Event
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		now := s.Now()
		changes := map[string]any{}
		wf := cfg.workflow(cur.Type)
		from := currentStage(wf, cur)
		quiet := ctx.Value(quietKey{}) != nil
		if in.Take {
			if in.Fields == nil {
				in.Fields = map[string]string{}
			}
			if cur.Assignee == "" && in.Assignee == nil {
				in.Assignee = &actor
			}
		}
		fields := cur.Fields
		if len(in.Fields) > 0 || in.Take {
			merged, err := MergeFields(cur.Type, cur.Fields, in.Fields, customDefs(cfg.Custom, cur.Type)...)
			if err != nil {
				return err
			}
			if in.Take {
				merged["acknowledgedBy"] = actor
				merged["acknowledgedAt"] = now.UTC().Format(time.RFC3339)
			}
			changed := map[string]bool{}
			for k := range in.Fields {
				changed[k] = true
			}
			if p := derive(cur.Type, merged, changed); p > 0 && (changed["impact"] || changed["urgency"]) && in.Priority == nil {
				in.Priority = &p
			}
			if !maps.Equal(merged, cur.Fields) {
				fields = merged
				changes["fields"] = in.Fields
			}
		}
		var target *Stage
		switch {
		case in.Stage != nil && *in.Stage != from:
			if !wf.Allows(from, *in.Stage) {
				return errTransition(wf, from, *in.Stage)
			}
			next, _ := wf.Stage(*in.Stage)
			target = &next
		case in.Stage == nil && in.Status != nil && *in.Status != cur.Status:
			next, ok := wf.ByStatus(from, *in.Status)
			if !ok {
				return ValidationError{fmt.Sprintf("il workflow %s non consente di passare a questo stato dalla fase %s", wf.Label, stageLabel(wf, from))}
			}
			target = &next
		}
		if target != nil && !quiet && ctx.Value(engineKey{}) == nil {
			// People complete a stage before leaving it, and bring what the
			// next one needs: the process engine checks the same on its moves.
			after := cur
			after.Fields = fields
			if in.Category != nil {
				after.Category = *in.Category
			}
			if in.Assignee != nil {
				after.Assignee = strings.TrimSpace(*in.Assignee)
			}
			cs, _ := wf.Stage(from)
			if miss := Missing(cs, after, wf.Fields); len(miss) > 0 {
				return ValidationError{fmt.Sprintf("completa la fase %s: %s", cs.Label, strings.Join(miss, ", "))}
			}
			if miss := MissingEntry(*target, after, wf.Fields); len(miss) > 0 {
				return ValidationError{fmt.Sprintf("per passare a %s servono: %s", target.Label, strings.Join(miss, ", "))}
			}
		}
		if target != nil && target.Swarm && cur.Assignee == "" && in.Assignee == nil && !quiet {
			// The swarm always has an owner: whoever sends the ticket there
			// (a workflow is not a person: an agent takes it with "Guida tu").
			owner := actor
			in.Assignee = &owner
		}
		if in.Priority != nil && *in.Priority != cur.Priority {
			changes["priority"] = *in.Priority
		}
		if in.Category != nil && *in.Category != cur.Category {
			changes["category"] = *in.Category
		}
		if in.Assignee != nil && strings.TrimSpace(*in.Assignee) != cur.Assignee {
			changes["assignee"] = strings.TrimSpace(*in.Assignee)
		}
		if in.Organization != nil && strings.TrimSpace(*in.Organization) != cur.Organization {
			changes["organization"] = strings.TrimSpace(*in.Organization)
		}
		if in.Tags != nil || len(in.AddTags) > 0 {
			next := cur.Tags
			if in.Tags != nil {
				next = *in.Tags
			}
			tags, err := NormalizeTags(append(append([]string{}, next...), in.AddTags...))
			if err != nil {
				return err
			}
			if !slices.Equal(tags, cur.Tags) {
				changes["tags"] = tags
			}
		}
		if target != nil {
			moved = &Event{Kind: EventStageChanged, From: from, Actor: actor}
			changes["stage"] = target.Key
			if target.Status != cur.Status {
				changes["status"] = target.Status
			}
			done := func(s string) bool { return s == "resolved" || s == "closed" }
			reopen := done(cur.Status) && !done(target.Status)
			if _, err := tx.Exec(ctx, `UPDATE tickets SET status = $2, stage = $5,
				resolved_at = CASE WHEN $2 IN ('resolved', 'closed') THEN coalesce(resolved_at, $3) ELSE NULL END,
				reopened = reopened + CASE WHEN $4 THEN 1 ELSE 0 END
				WHERE id = $1`, id, target.Status, now, reopen, target.Key); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, stage, at) VALUES ($1, $2, $3, $4, $5)`,
				tenantID, id, target.Status, target.Key, now); err != nil {
				return err
			}
		}
		if p, ok := changes["priority"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET priority = $2, sla_warned_at = NULL, sla_breached_at = NULL WHERE id = $1`, id, p); err != nil {
				return err
			}
		}
		if a, ok := changes["assignee"]; ok {
			assigned = &Event{Kind: EventAssigned, From: cur.Assignee, Actor: actor}
			if _, err := tx.Exec(ctx, `UPDATE tickets SET assignee = $2 WHERE id = $1`, id, a); err != nil {
				return err
			}
			// The owner leads the swarm, so they are no longer listed in it.
			if _, err := tx.Exec(ctx, `DELETE FROM ticket_swarm WHERE ticket_id = $1 AND member = $2`, id, a); err != nil {
				return err
			}
		}
		if c, ok := changes["category"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET category = $2 WHERE id = $1`, id, c); err != nil {
				return err
			}
		}
		if o, ok := changes["organization"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET organization = $2 WHERE id = $1`, id, o); err != nil {
				return err
			}
		}
		if tg, ok := changes["tags"]; ok {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET tags = $2 WHERE id = $1`, id, tg); err != nil {
				return err
			}
		}
		if _, ok := changes["fields"]; ok {
			raw, err := json.Marshal(fields)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE tickets SET fields = $2 WHERE id = $1`, id, raw); err != nil {
				return err
			}
		}
		if len(changes) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, id, now); err != nil {
				return err
			}
			if err := db.Audit(ctx, tx, tenantID, actor, "ticket.updated", "ticket", id, changes); err != nil {
				return err
			}
		}
		t, err = getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		list := []Ticket{t}
		if err := s.loadDetails(ctx, tx, list); err != nil {
			return err
		}
		t = list[0]
		// Replies and notes stay part of the ticket's record after every change.
		return loadFull(ctx, tx, &t)
	})
	if err != nil {
		return Ticket{}, err
	}
	s.decorate(&t, cfg)
	if assigned != nil {
		assigned.Ticket = t
		s.emit(ctx, tenantID, *assigned)
	}
	if moved != nil {
		moved.Ticket = t
		s.emit(ctx, tenantID, *moved)
	}
	return t, nil
}

// SubmitSurvey stores CSAT/CES feedback for a resolved ticket.
func (s *Service) SubmitSurvey(ctx context.Context, tenantID, id string, in Survey) (Ticket, error) {
	if in.CSAT == nil && in.CES == nil {
		return Ticket{}, ValidationError{"indica almeno CSAT o CES"}
	}
	if in.CSAT != nil && (*in.CSAT < 1 || *in.CSAT > 5) {
		return Ticket{}, ValidationError{"CSAT va da 1 a 5"}
	}
	if in.CES != nil && (*in.CES < 1 || *in.CES > 7) {
		return Ticket{}, ValidationError{"CES va da 1 a 7"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO xla_responses (tenant_id, ticket_id, csat, ces, comment) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (ticket_id) DO UPDATE SET csat = EXCLUDED.csat, ces = EXCLUDED.ces, comment = EXCLUDED.comment`,
			tenantID, id, in.CSAT, in.CES, in.Comment)
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, "requester", "xla.measured", "ticket", id, in)
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

// loadDetails fetches status history and survey answers for the given tickets.
func (s *Service) loadDetails(ctx context.Context, tx pgx.Tx, ts []Ticket) error {
	if len(ts) == 0 {
		return nil
	}
	idx := map[string]int{}
	ids := make([]string, len(ts))
	for i, t := range ts {
		idx[t.ID] = i
		ids[i] = t.ID
	}
	rows, err := tx.Query(ctx, `SELECT ticket_id, status, coalesce(stage, ''), at FROM ticket_status_events WHERE ticket_id = ANY($1::uuid[]) ORDER BY at, id`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id string
		var ev StatusEvent
		if err := rows.Scan(&id, &ev.Status, &ev.Stage, &ev.At); err != nil {
			rows.Close()
			return err
		}
		ts[idx[id]].History = append(ts[idx[id]].History, ev)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT ticket_id, member FROM ticket_swarm WHERE ticket_id = ANY($1::uuid[]) ORDER BY added_at, member`, ids)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id, m string
		if err := rows.Scan(&id, &m); err != nil {
			rows.Close()
			return err
		}
		ts[idx[id]].Swarm = append(ts[idx[id]].Swarm, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rows, err = tx.Query(ctx, `SELECT ticket_id, csat, ces, comment FROM xla_responses WHERE ticket_id = ANY($1::uuid[])`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var sv Survey
		var csat, ces *int16
		if err := rows.Scan(&id, &csat, &ces, &sv.Comment); err != nil {
			return err
		}
		if csat != nil {
			v := int(*csat)
			sv.CSAT = &v
		}
		if ces != nil {
			v := int(*ces)
			sv.CES = &v
		}
		ts[idx[id]].Survey = &sv
	}
	return rows.Err()
}

// decorate computes SLA and XLA from the stored facts.
func (s *Service) decorate(t *Ticket, cfg Config) {
	if t.History == nil {
		t.History = []StatusEvent{}
	}
	if t.Swarm == nil {
		t.Swarm = []string{}
	}
	if t.Fields == nil {
		t.Fields = map[string]string{}
	}
	if t.Tags == nil {
		t.Tags = []string{}
	}
	wf := cfg.workflow(t.Type)
	t.Stage = currentStage(wf, *t)
	for i, ev := range t.History {
		t.History[i].Label = historyLabel(wf, ev)
	}
	_, _, t.SLAPlan = cfg.clock(t)
	t.SLA = cfg.evaluate(t, s.Now())

	sig := xla.Signals{Sentiment: t.sentiment, Reopened: t.Reopened}
	if t.Survey != nil {
		sig.CSAT, sig.CES = t.Survey.CSAT, t.Survey.CES
	}
	t.XLA = xla.Score(sig, cfg.Weights, cfg.Thresholds)
}

// evaluate measures the SLA of a ticket on its plan or the general
// calendar.
func (c Config) evaluate(t *Ticket, now time.Time) sla.Status {
	cal, _, _ := c.clock(t)
	return sla.Evaluate(cal, slaInput(c, t), now)
}

// slaInput turns the stored facts of a ticket into the SLA clock: the
// target for its priority and a pause for every stretch spent pending.
func slaInput(cfg Config, t *Ticket) sla.Input {
	_, policy, _ := cfg.clock(t)
	in := sla.Input{OpenedAt: t.CreatedAt, Target: policy.ResolutionMinutes[t.Priority]}
	if t.ResolvedAt != nil {
		in.ResolvedAt = *t.ResolvedAt
	}
	var open *sla.Interval
	for _, ev := range t.History {
		if ev.Status == "pending" && open == nil {
			open = &sla.Interval{Start: ev.At}
		} else if ev.Status != "pending" && open != nil {
			open.End = ev.At
			in.Pauses = append(in.Pauses, *open)
			open = nil
		}
	}
	if open != nil {
		in.Pauses = append(in.Pauses, *open)
	}
	return in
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

// currentStage is the ticket's stage in the workflow of the current mode:
// stages of the other mode map through aliases, and a stage the workflow
// does not know falls back to the first stage with the ticket's status.
func currentStage(w Workflow, t Ticket) string {
	if s, ok := w.Stage(t.Stage); ok && s.Status == t.Status {
		return s.Key
	}
	return w.stageForStatus(t.Status)
}

// historyLabel names a past stage, looking it up in the current process,
// then in the ready processes of both models, before falling back to the
// stage its status implies.
func historyLabel(cur Workflow, ev StatusEvent) string {
	if s, ok := cur.Stage(ev.Stage); ok {
		return s.Label
	}
	for _, mode := range []string{ModeITIL, ModeSwarming} {
		if s, ok := WorkflowFor(cur.Type, mode).Stage(ev.Stage); ok {
			return s.Label
		}
	}
	return stageLabel(cur, cur.stageForStatus(ev.Status))
}

func stageLabel(w Workflow, key string) string {
	s, _ := w.Stage(key)
	return s.Label
}
