package ticket

import (
	"context"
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

// Stage is one state of a workflow. Status is the lifecycle the stage
// belongs to, which drives the SLA clock and the list views: "pending"
// pauses the clock, "resolved" and "closed" stop it.
type Stage struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Status string   `json:"status"`
	Hint   string   `json:"hint"`
	Next   []string `json:"next"`
	// Swarm marks the stage where the swarm works the ticket.
	Swarm bool `json:"swarm,omitempty"`
}

// Workflow is the state machine of one ticket type in one mode.
type Workflow struct {
	Type   string  `json:"type"`
	Label  string  `json:"label"`
	Prefix string  `json:"prefix"`
	Stages []Stage `json:"stages"`
	// aliases maps stages of the other mode to this one, so tickets opened
	// before the mode changed keep moving.
	aliases map[string]string
}

// Stage returns the stage with the given key, following aliases.
func (w Workflow) Stage(key string) (Stage, bool) {
	if a, ok := w.aliases[key]; ok {
		key = a
	}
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
// rows written before workflows existed.
func (w Workflow) stageForStatus(status string) string {
	for _, s := range w.Stages {
		if s.Status == status {
			return s.Key
		}
	}
	return w.Initial().Key
}

func st(key, label, status, hint string, next ...string) Stage {
	return Stage{Key: key, Label: label, Status: status, Hint: hint, Next: next}
}

func incidentITIL() Workflow {
	return Workflow{Type: TypeIncident, Stages: []Stage{
		st("new", "Registrato", "new", "Registrato e classificato dal service desk", "l1", "l2", "waiting", "resolved"),
		st("l1", "Primo livello", "in_progress", "Diagnosi del service desk", "l2", "waiting", "resolved"),
		st("l2", "Secondo livello", "in_progress", "Escalation funzionale agli specialisti", "l1", "waiting", "resolved"),
		st("waiting", "In attesa", "pending", "In attesa del richiedente o di terzi: SLA in pausa", "l1", "l2", "resolved"),
		st("resolved", "Risolto", "resolved", "Soluzione applicata, in attesa di conferma", "closed", "l1"),
		st("closed", "Chiuso", "closed", "Chiuso dopo la conferma"),
	}, aliases: map[string]string{"swarm": "l1"}}
}

func incidentSwarming() Workflow {
	sw := st("swarm", "Nello sciame", "in_progress", "Lo sciame lavora il ticket insieme, guidato da un owner", "waiting", "resolved")
	sw.Swarm = true
	return Workflow{Type: TypeIncident, Stages: []Stage{
		st("new", "Registrato", "new", "Registrato, va subito allo sciame senza livelli", "swarm", "waiting", "resolved"),
		sw,
		st("waiting", "In attesa", "pending", "In attesa del richiedente o di terzi: SLA in pausa", "swarm", "resolved"),
		st("resolved", "Risolto", "resolved", "Soluzione applicata, in attesa di conferma", "closed", "swarm"),
		st("closed", "Chiuso", "closed", "Chiuso dopo la conferma"),
	}, aliases: map[string]string{"l1": "swarm", "l2": "swarm"}}
}

func requestWorkflow(mode string) Workflow {
	work := st("fulfillment", "In evasione", "in_progress", "Il gruppo di supporto evade la richiesta", "waiting", "fulfilled")
	aliases := map[string]string{"swarm": "fulfillment"}
	if mode == ModeSwarming {
		work = st("swarm", "Nello sciame", "in_progress", "Lo sciame evade la richiesta insieme, guidato da un owner", "waiting", "fulfilled")
		work.Swarm = true
		aliases = map[string]string{"fulfillment": "swarm"}
	}
	return Workflow{Type: TypeRequest, Stages: []Stage{
		st("new", "Inoltrata", "new", "Richiesta ricevuta dal catalogo o dal service desk", "approval", work.Key, "rejected"),
		st("approval", "In approvazione", "pending", "In attesa dell'approvazione del responsabile: SLA in pausa", work.Key, "rejected"),
		work,
		st("waiting", "In attesa", "pending", "In attesa del richiedente: SLA in pausa", work.Key, "fulfilled"),
		st("fulfilled", "Evasa", "resolved", "Richiesta evasa, in attesa di conferma", "closed", work.Key),
		st("closed", "Chiusa", "closed", "Chiusa dopo la conferma"),
		st("rejected", "Respinta", "closed", "Non approvata"),
	}, aliases: aliases}
}

func problemWorkflow() Workflow {
	return Workflow{Type: TypeProblem, Stages: []Stage{
		st("new", "Registrato", "new", "Problema registrato a partire da uno o più incident", "analysis", "closed"),
		st("analysis", "Analisi delle cause", "in_progress", "Ricerca della causa radice", "known_error", "resolved"),
		st("known_error", "Errore noto", "in_progress", "Causa nota e workaround documentato, in attesa della soluzione definitiva", "analysis", "resolved"),
		st("resolved", "Risolto", "resolved", "Causa rimossa, spesso tramite un change", "closed", "analysis"),
		st("closed", "Chiuso", "closed", "Chiuso"),
	}}
}

func changeWorkflow() Workflow {
	return Workflow{Type: TypeChange, Stages: []Stage{
		st("new", "Richiesto", "new", "Richiesta di change registrata", "assessment", "rejected"),
		st("assessment", "Valutazione", "in_progress", "Analisi di impatto, rischio e piano di rollback", "approval", "rejected"),
		st("approval", "In approvazione", "pending", "In attesa del CAB o del responsabile del change", "scheduled", "assessment", "rejected"),
		st("scheduled", "Pianificato", "in_progress", "Approvato e pianificato nella finestra di rilascio", "implementation"),
		st("implementation", "In implementazione", "in_progress", "Change in corso", "review"),
		st("review", "Revisione", "in_progress", "Revisione post implementazione: esito e lezioni apprese", "closed"),
		st("closed", "Chiuso", "closed", "Change completato e revisionato"),
		st("rejected", "Respinto", "closed", "Non approvato"),
	}}
}

// WorkflowFor returns the workflow of a ticket type in the given mode.
func WorkflowFor(typ, mode string) Workflow {
	var w Workflow
	switch typ {
	case TypeRequest:
		w = requestWorkflow(mode)
	case TypeProblem:
		w = problemWorkflow()
	case TypeChange:
		w = changeWorkflow()
	default:
		if mode == ModeSwarming {
			w = incidentSwarming()
		} else {
			w = incidentITIL()
		}
	}
	w.Label, w.Prefix = typeLabel[w.Type], typePrefix[w.Type]
	return w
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
	mode := cfg.Mode
	if !ValidMode(mode) {
		mode = ModeITIL
	}
	return mode, Workflows(mode), nil
}
