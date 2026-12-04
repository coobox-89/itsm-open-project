package ticket

import (
	"context"
	"fmt"
	"slices"
)

// Workflow modes chosen in the admin console. ITIL base runs incidents and
// service requests through first and second level support; swarming sends
// them straight to a swarm of experts led by one owner, without tiers.
// Problems and changes follow ITIL in both modes.
const (
	ModeITIL     = "itil"
	ModeSwarming = "swarming"
)

// Ticket types. Service requests keep the stored value "request".
const (
	TypeIncident = "incident"
	TypeRequest  = "request"
	TypeProblem  = "problem"
	TypeChange   = "change"
)

// Types lists every ticket type in display order.
var Types = []string{TypeIncident, TypeRequest, TypeProblem, TypeChange}

var typePrefix = map[string]string{TypeIncident: "INC", TypeRequest: "REQ", TypeProblem: "PRB", TypeChange: "CHG"}

var typeLabel = map[string]string{TypeIncident: "Incident", TypeRequest: "Service request", TypeProblem: "Problem", TypeChange: "Change"}

// Stage is one state of a workflow, compiled from a stage (or an approval
// being waited for) of the ticket type's process. Status is the lifecycle
// the stage belongs to, which drives the SLA clock and the list views:
// "pending" pauses the clock, "resolved" and "closed" stop it.
type Stage struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Status string   `json:"status"`
	Hint   string   `json:"hint"`
	Next   []string `json:"next"`
	// Swarm marks the stage where the swarm works the ticket.
	Swarm bool `json:"swarm,omitempty"`
	// Kind is "triage", "swarm", "approval" or empty.
	Kind string `json:"kind,omitempty"`
	// Show lists the ITIL fields the stage shows; Require those needed to
	// complete it, Entry those needed to enter it.
	Show    []string `json:"show"`
	Require []string `json:"require"`
	Entry   []string `json:"entry"`
	// Checklist holds the triage checks (ack, category, priority, assignee).
	Checklist []string `json:"checklist"`
	// Auto moves the ticket on by itself once the stage is complete.
	Auto bool `json:"auto,omitempty"`
	// AutoCloseDays closes the ticket that stays this many days here.
	AutoCloseDays int `json:"autoCloseDays,omitempty"`
}

// Workflow is the state machine of one ticket type in one mode, compiled
// from its process.
type Workflow struct {
	Type   string  `json:"type"`
	Label  string  `json:"label"`
	Prefix string  `json:"prefix"`
	Mode   string  `json:"mode"`
	Stages []Stage `json:"stages"`
	// Fields are the ITIL fields of the type in this model.
	Fields []FieldDef `json:"fields"`
	// Custom tells whether the tenant changed the ready process.
	Custom bool         `json:"custom"`
	Graph  ProcessGraph `json:"graph"`
}

// Stage returns the stage with the given key.
func (w Workflow) Stage(key string) (Stage, bool) {
	for _, s := range w.Stages {
		if s.Key == key {
			return s, true
		}
	}
	return Stage{}, false
}

// Initial is the stage of a new ticket.
func (w Workflow) Initial() Stage { return w.Stages[0] }

// Allows reports whether the workflow lets a ticket move from one stage to
// another.
func (w Workflow) Allows(from, to string) bool {
	cur, ok := w.Stage(from)
	return ok && slices.Contains(cur.Next, to)
}

// ByStatus picks the first stage reachable from the current one whose
// lifecycle status is the one asked, for clients that only know statuses.
func (w Workflow) ByStatus(from, status string) (Stage, bool) {
	cur, ok := w.Stage(from)
	if !ok {
		return Stage{}, false
	}
	for _, k := range cur.Next {
		if s, _ := w.Stage(k); s.Status == status {
			return s, true
		}
	}
	return Stage{}, false
}

// stageForStatus is the stage a ticket gets from its status alone: used for
// rows written before workflows existed, or whose stage was removed from
// the process.
func (w Workflow) stageForStatus(status string) string {
	for _, s := range w.Stages {
		if s.Status == status && s.Kind != "approval" {
			return s.Key
		}
	}
	return w.Initial().Key
}

// WorkflowFor returns the ready workflow of a ticket type in the given mode.
func WorkflowFor(typ, mode string) Workflow {
	if !ValidMode(mode) {
		mode = ModeITIL
	}
	if _, ok := typePrefix[typ]; !ok {
		typ = TypeIncident
	}
	return Compile(typ, mode, DefaultProcess(typ, mode))
}

// Workflows returns every workflow of a mode, in display order.
func Workflows(mode string) []Workflow {
	out := make([]Workflow, len(Types))
	for i, t := range Types {
		out[i] = WorkflowFor(t, mode)
	}
	return out
}

// ValidMode reports whether m is a workflow mode.
func ValidMode(m string) bool { return m == ModeITIL || m == ModeSwarming }

// TenantWorkflows returns the tenant's workflow mode and its workflows.
func (s *Service) TenantWorkflows(ctx context.Context, tenantID string) (string, []Workflow, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return "", nil, err
	}
	out := make([]Workflow, len(Types))
	for i, t := range Types {
		out[i] = cfg.workflow(t)
	}
	return cfg.Mode, out, nil
}

// KeyFor is the code people use for a ticket, e.g. INC-42.
func KeyFor(typ string, number int64) string {
	p, ok := typePrefix[typ]
	if !ok {
		p = "TKT"
	}
	return fmt.Sprintf("%s-%d", p, number)
}

// LooksLikeUUID reports whether s has the shape of a UUID.
func LooksLikeUUID(s string) bool { return looksLikeUUID(s) }
