package ticket

import (
	"fmt"
	"maps"
	"net/mail"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A process is the workflow of one ticket type drawn in the visual designer:
// stages where people work, yes/no decisions, and actions that run on the
// way from one stage to the next (approvals, emails, notifications,
// assignments, conversions). The process decides the stages of the ticket,
// the fields its forms ask for and which moves the agents are offered.

// Process node types.
const (
	PStart    = "start"
	PStage    = "stage"
	PDecision = "decision"
	PApproval = "approval"
	PEmail    = "email"
	PNotify   = "notify"
	PAssign   = "assign"
	PSetField = "set_field"
	PNote     = "note"
	PConvert  = "convert"
	PCreate   = "create_ticket"
)

// ProcessGraph is the drawing saved by the designer.
type ProcessGraph struct {
	Nodes []PNode `json:"nodes"`
	Edges []PEdge `json:"edges"`
}

// PNode is one block. Data holds its settings as text; lists are separated
// by commas.
type PNode struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Position PPosition         `json:"position"`
	Data     map[string]string `json:"data"`
}

// PPosition is where the block sits on the canvas.
type PPosition struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// PEdge joins a block to the next; Handle names the branch of decisions
// ("yes"/"no") and approvals ("approved"/"rejected").
type PEdge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Handle string `json:"sourceHandle,omitempty"`
	Target string `json:"target"`
}

// Node returns the block with the given id.
func (g ProcessGraph) Node(id string) (PNode, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return PNode{}, false
}

// Out lists the edges leaving a block, on one branch or on all of them.
func (g ProcessGraph) Out(id, handle string) []PEdge {
	var out []PEdge
	for _, e := range g.Edges {
		if e.Source == id && (handle == "" || e.Handle == handle) {
			out = append(out, e)
		}
	}
	return out
}

func (g ProcessGraph) start() (PNode, bool) {
	for _, n := range g.Nodes {
		if n.Type == PStart {
			return n, true
		}
	}
	return PNode{}, false
}

// IsStop reports whether a block is where a ticket rests: a stage, an
// approval being waited for, or a conversion to another type.
func IsStop(typ string) bool { return typ == PStage || typ == PApproval || typ == PConvert }

// List splits a comma separated setting.
func List(s string) []string {
	out := []string{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var stageID = regexp.MustCompile(`^[a-z_0-9]{1,30}$`)

var validStageStatus = map[string]bool{"new": true, "in_progress": true, "pending": true, "resolved": true, "closed": true}

// Checks of the triage block: taken in charge, categorised, prioritised,
// assigned.
var triageChecks = map[string]string{
	"ack":      "Preso in carico",
	"category": "Categorizzato",
	"priority": "Prioritizzato (impatto e urgenza)",
	"assignee": "Assegnato",
}

// Condition fields that are not ITIL fields.
var coreFields = map[string]bool{"type": true, "priority": true, "category": true, "requester": true, "title": true, "assignee": true, "description": true}

var condOps = map[string]bool{"eq": true, "neq": true, "lte": true, "gte": true, "contains": true, "empty": true, "notempty": true}

func pinvalid(n PNode, format string, args ...any) error {
	label := n.Data["label"]
	if label == "" {
		label = n.Type
	}
	return ValidationError{fmt.Sprintf("blocco %q: %s", label, fmt.Sprintf(format, args...))}
}

func validPerson(v string) bool {
	switch {
	case v == "requester" || v == "assignee" || v == "admin" || v == "manager":
		return true
	case strings.HasPrefix(v, "field:"):
		return true
	}
	_, err := mail.ParseAddress(v)
	return err == nil
}

// ValidateProcess checks that a process of a ticket type can run.
func ValidateProcess(typ string, g ProcessGraph) error {
	if _, ok := typePrefix[typ]; !ok {
		return ValidationError{"tipo di ticket non valido"}
	}
	if len(g.Nodes) > 120 || len(g.Edges) > 240 {
		return ValidationError{"il processo è troppo grande (massimo 120 blocchi)"}
	}
	byID := map[string]PNode{}
	starts, closing := 0, 0
	for _, n := range g.Nodes {
		if n.ID == "" || len(n.ID) > 60 {
			return ValidationError{"un blocco non ha un identificativo valido"}
		}
		if _, dup := byID[n.ID]; dup {
			return ValidationError{"due blocchi hanno lo stesso identificativo"}
		}
		byID[n.ID] = n
		d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
		if IsStop(n.Type) && !stageID.MatchString(n.ID) {
			return pinvalid(n, "identificativo non valido (lettere minuscole, cifre e _)")
		}
		switch n.Type {
		case PStart:
			starts++
		case PStage:
			if d("label") == "" || len([]rune(d("label"))) > 60 {
				return pinvalid(n, "dai un nome alla fase (massimo 60 caratteri)")
			}
			if !validStageStatus[d("status")] {
				return pinvalid(n, "scegli lo stato del ciclo di vita")
			}
			if d("status") == "closed" {
				closing++
			}
			for _, k := range append(append(List(d("show")), List(d("require"))...), List(d("entry"))...) {
				if def, ok := fieldDef(typ, k); !ok || def.Kind == KindSystem {
					return pinvalid(n, "il campo %q non esiste per questo tipo di ticket", k)
				}
			}
			for _, c := range List(d("checklist")) {
				if _, ok := triageChecks[c]; !ok {
					return pinvalid(n, "controllo %q sconosciuto", c)
				}
			}
			if v := d("autoCloseDays"); v != "" {
				if x, err := strconv.Atoi(v); err != nil || x < 1 || x > 90 {
					return pinvalid(n, "la chiusura automatica va da 1 a 90 giorni")
				}
			}
		case PDecision:
			if d("label") == "" {
				return pinvalid(n, "scrivi la domanda")
			}
			if d("mode") == "auto" {
				field := d("field")
				if _, ok := fieldDef(typ, field); !ok && !coreFields[field] {
					return pinvalid(n, "scegli il campo da verificare")
				}
				if !condOps[d("op")] {
					return pinvalid(n, "scegli il confronto")
				}
			} else if d("mode") != "manual" {
				return pinvalid(n, "scegli se la risposta la dà l'agente o il sistema")
			}
		case PApproval:
			if !validPerson(d("approver")) {
				return pinvalid(n, "indica chi approva")
			}
		case PEmail:
			if !validPerson(d("to")) || d("subject") == "" {
				return pinvalid(n, "indica destinatario e oggetto")
			}
		case PNotify:
			if !validPerson(d("to")) || d("message") == "" {
				return pinvalid(n, "indica destinatario e messaggio")
			}
		case PAssign:
			if d("assignee") == "" && d("group") == "" {
				return pinvalid(n, "scegli l'agente o il gruppo")
			}
		case PSetField:
			field := d("field")
			if field == "priority" {
				if v, err := strconv.Atoi(d("value")); err != nil || v < 1 || v > 4 {
					return pinvalid(n, "la priorità va da 1 a 4")
				}
			} else if field == "category" {
				if d("value") == "" {
					return pinvalid(n, "scegli la categoria")
				}
			} else if _, err := cleanField(typ, field, d("value")); err != nil {
				return pinvalid(n, "%s", err.Error())
			}
		case PNote:
			if d("body") == "" {
				return pinvalid(n, "scrivi il testo della nota")
			}
		case PConvert:
			to := d("to")
			if _, ok := typePrefix[to]; !ok || to == typ {
				return pinvalid(n, "scegli il tipo in cui convertire il ticket")
			}
		case PCreate:
			to := d("ticketType")
			if _, ok := typePrefix[to]; !ok {
				return pinvalid(n, "scegli il tipo di ticket da aprire")
			}
			if d("title") == "" {
				return pinvalid(n, "scrivi il titolo del ticket da aprire")
			}
			if k := d("linkField"); k != "" {
				if def, ok := fieldDef(typ, k); !ok || (def.Kind != KindTicket && def.Kind != KindTickets) {
					return pinvalid(n, "il campo di collegamento deve essere un riferimento a ticket")
				}
			}
			if k := d("backField"); k != "" {
				if def, ok := fieldDef(to, k); !ok || (def.Kind != KindTicket && def.Kind != KindTickets) {
					return pinvalid(n, "il campo di ritorno deve essere un riferimento a ticket")
				}
			}
		default:
			return ValidationError{fmt.Sprintf("tipo di blocco sconosciuto: %q", n.Type)}
		}
	}
	if starts != 1 {
		return ValidationError{"il processo deve avere un solo blocco di ingresso"}
	}
	if closing == 0 {
		return ValidationError{"il processo deve avere almeno una fase con stato chiuso"}
	}
	branches := map[string][]string{PDecision: {"yes", "no"}, PApproval: {"approved", "rejected"}}
	outs := map[string][]PEdge{}
	for _, e := range g.Edges {
		src, ok1 := byID[e.Source]
		dst, ok2 := byID[e.Target]
		if !ok1 || !ok2 {
			return ValidationError{"un collegamento punta a un blocco che non esiste"}
		}
		if dst.Type == PStart {
			return ValidationError{"il blocco di ingresso non può ricevere collegamenti"}
		}
		if e.Source == e.Target {
			return pinvalid(src, "un blocco non può collegarsi a se stesso")
		}
		if bs, ok := branches[src.Type]; ok && !slices.Contains(bs, e.Handle) {
			return pinvalid(src, "collega le uscite %s", strings.Join(bs, " e "))
		}
		outs[e.Source] = append(outs[e.Source], e)
	}
	for _, n := range g.Nodes {
		es := outs[n.ID]
		switch n.Type {
		case PStart:
			if len(es) != 1 || byID[es[0].Target].Type != PStage {
				return pinvalid(n, "collega l'ingresso alla prima fase")
			}
		case PStage:
			if n.Data["status"] != "closed" && len(es) == 0 {
				return pinvalid(n, "una fase aperta deve portare da qualche parte")
			}
		case PDecision:
			for _, b := range []string{"yes", "no"} {
				if c := countHandle(es, b); c != 1 {
					return pinvalid(n, "collega una volta sia il Sì sia il No")
				}
			}
		case PApproval:
			for _, b := range []string{"approved", "rejected"} {
				if c := countHandle(es, b); c != 1 {
					return pinvalid(n, "collega una volta sia Approvato sia Respinto")
				}
				// After the answer the process goes on by itself: a question
				// for the agent must come after a stage.
				if _, ok := g.AutoRoute(n.ID, b, Ticket{Fields: map[string]string{}}); !ok && askedAfter(g, n.ID, b) {
					return pinvalid(n, "dopo l'approvazione metti una fase prima delle domande all'agente")
				}
			}
		case PConvert:
			if len(es) > 0 {
				return pinvalid(n, "la conversione fa uscire il ticket dal processo: niente collegamenti in uscita")
			}
		default:
			if len(es) != 1 {
				return pinvalid(n, "collega l'azione al blocco successivo")
			}
		}
	}
	// Decisions and actions must always lead to a stop: a loop made only of
	// them would never end.
	state := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if IsStop(byID[id].Type) {
			return true
		}
		switch state[id] {
		case 1:
			return false
		case 2:
			return true
		}
		state[id] = 1
		for _, e := range outs[id] {
			if !visit(e.Target) {
				return false
			}
		}
		state[id] = 2
		return true
	}
	for id, n := range byID {
		if !IsStop(n.Type) && !visit(id) {
			return ValidationError{"condizioni e azioni formano un ciclo: ogni percorso deve arrivare a una fase"}
		}
	}
	// Every block must be reachable from the start.
	seen := map[string]bool{}
	st, _ := g.start()
	queue := []string{st.ID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, e := range outs[id] {
			queue = append(queue, e.Target)
		}
	}
	for _, n := range g.Nodes {
		if !seen[n.ID] {
			return pinvalid(n, "non è raggiungibile dall'ingresso")
		}
	}
	return nil
}

// askedAfter reports whether a manual decision is met after a branch
// before any stop.
func askedAfter(g ProcessGraph, id, handle string) bool {
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(id string) bool {
		if seen[id] {
			return false
		}
		seen[id] = true
		n, ok := g.Node(id)
		if !ok || IsStop(n.Type) {
			return false
		}
		if n.Type == PDecision && n.Data["mode"] != "auto" {
			return true
		}
		for _, e := range g.Out(id, "") {
			if walk(e.Target) {
				return true
			}
		}
		return false
	}
	for _, e := range g.Out(id, handle) {
		if walk(e.Target) {
			return true
		}
	}
	return false
}

func countHandle(es []PEdge, h string) int {
	c := 0
	for _, e := range es {
		if e.Handle == h {
			c++
		}
	}
	return c
}

// Evaluate checks an automatic decision on a ticket. Fields are looked up
// among the core ticket fields first, then among the ITIL fields.
func Evaluate(t Ticket, field, op, value string) bool {
	var got string
	switch field {
	case "type":
		got = t.Type
	case "priority":
		got = strconv.Itoa(t.Priority)
	case "category":
		got = t.Category
	case "requester":
		got = t.Requester
	case "title":
		got = t.Title
	case "assignee":
		got = t.Assignee
	case "description":
		got = t.Description
	default:
		got = t.Fields[field]
	}
	g, v := strings.ToLower(strings.TrimSpace(got)), strings.ToLower(strings.TrimSpace(value))
	switch op {
	case "eq":
		return g == v
	case "neq":
		return g != v
	case "contains":
		return v != "" && strings.Contains(g, v)
	case "empty":
		return g == ""
	case "notempty":
		return g != ""
	case "lte", "gte":
		a, err1 := strconv.ParseFloat(g, 64)
		b, err2 := strconv.ParseFloat(v, 64)
		if err1 != nil || err2 != nil {
			return false
		}
		if op == "lte" {
			return a <= b
		}
		return a >= b
	}
	return false
}

// Step is one block crossed on the way to the next stop.
type Step struct {
	Node   PNode
	Branch string // the branch taken out of a decision
}

// Route finds the way from a stop to the target stop. Automatic decisions
// follow their evaluation on the ticket; a manual decision follows the
// answer given, or any branch that reaches the target when none was given
// (choosing the target answers the question). set_field actions met on the
// way are applied to the ticket the decisions see.
func (g ProcessGraph) Route(from string, t Ticket, target string, answers map[string]string) ([]Step, bool) {
	sim := t
	sim.Fields = map[string]string{}
	for k, v := range t.Fields {
		sim.Fields[k] = v
	}
	var path []Step
	var walk func(id string, depth int) bool
	walk = func(id string, depth int) bool {
		if depth > 150 {
			return false
		}
		n, ok := g.Node(id)
		if !ok {
			return false
		}
		if IsStop(n.Type) {
			if n.ID == target {
				path = append(path, Step{Node: n})
				return true
			}
			return false
		}
		switch n.Type {
		case PDecision:
			var branches []string
			if n.Data["mode"] == "auto" {
				if Evaluate(sim, n.Data["field"], n.Data["op"], n.Data["value"]) {
					branches = []string{"yes"}
				} else {
					branches = []string{"no"}
				}
			} else if a := answers[n.ID]; a == "yes" || a == "no" {
				branches = []string{a}
			} else {
				branches = []string{"yes", "no"}
			}
			for _, b := range branches {
				path = append(path, Step{Node: n, Branch: b})
				for _, e := range g.Out(n.ID, b) {
					if walk(e.Target, depth+1) {
						return true
					}
				}
				path = path[:len(path)-1]
			}
			return false
		default:
			var undo func()
			if n.Type == PSetField {
				k, v := n.Data["field"], n.Data["value"]
				switch k {
				case "priority":
					old := sim.Priority
					p, _ := strconv.Atoi(v)
					sim.Priority = p
					undo = func() { sim.Priority = old }
				case "category":
					old := sim.Category
					sim.Category = v
					undo = func() { sim.Category = old }
				default:
					old, had := sim.Fields[k]
					sim.Fields[k] = v
					undo = func() {
						if had {
							sim.Fields[k] = old
						} else {
							delete(sim.Fields, k)
						}
					}
				}
			}
			path = append(path, Step{Node: n})
			for _, e := range g.Out(n.ID, "") {
				if walk(e.Target, depth+1) {
					return true
				}
			}
			path = path[:len(path)-1]
			if undo != nil {
				undo()
			}
			return false
		}
	}
	src, ok := g.Node(from)
	if !ok {
		return nil, false
	}
	handles := []string{""}
	if src.Type == PApproval {
		handles = []string{answers[src.ID]}
	}
	for _, h := range handles {
		for _, e := range g.Out(src.ID, h) {
			if walk(e.Target, 0) {
				return path, true
			}
		}
	}
	return nil, false
}

// reachable lists the stops reached from a block through decisions and
// actions, on every branch.
func (g ProcessGraph) reachable(id, handle string) []string {
	out := []string{}
	seen := map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		n, ok := g.Node(id)
		if !ok {
			return
		}
		if IsStop(n.Type) {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
			return
		}
		for _, e := range g.Out(id, "") {
			walk(e.Target)
		}
	}
	for _, e := range g.Out(id, handle) {
		walk(e.Target)
	}
	return out
}

var approvalLabel = func(n PNode) string {
	if l := strings.TrimSpace(n.Data["label"]); l != "" {
		return l
	}
	return "In approvazione"
}

// Compile turns a process into the workflow of a ticket type: its stages in
// the order they are met, the moves each allows, and the fields the forms
// show.
func Compile(typ, mode string, g ProcessGraph) Workflow {
	w := Workflow{Type: typ, Mode: mode, Label: typeLabel[typ], Prefix: typePrefix[typ], Graph: g, Fields: Fields(typ, mode)}
	allowed := map[string]bool{}
	for _, d := range w.Fields {
		allowed[d.Key] = true
	}
	keep := func(keys []string) []string {
		out := []string{}
		for _, k := range keys {
			if allowed[k] && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
		return out
	}
	// Breadth first from the start, yes before no, gives the reading order.
	order := []string{}
	seen := map[string]bool{}
	st, _ := g.start()
	queue := []string{st.ID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		seen[id] = true
		n, _ := g.Node(id)
		if IsStop(n.Type) && n.Type != PConvert {
			order = append(order, id)
		}
		es := g.Out(id, "")
		slices.SortStableFunc(es, func(a, b PEdge) int {
			rank := map[string]int{"yes": 0, "approved": 0, "": 1, "no": 2, "rejected": 2}
			return rank[a.Handle] - rank[b.Handle]
		})
		for _, e := range es {
			queue = append(queue, e.Target)
		}
	}
	// The entry stage stays first; the others follow the drawing, top to
	// bottom and left to right, with the closing stages at the end.
	if len(order) > 2 {
		rest := order[1:]
		sortKey := func(id string) (bool, float64, float64) {
			n, _ := g.Node(id)
			return n.Type == PStage && strings.TrimSpace(n.Data["status"]) == "closed", n.Position.Y, n.Position.X
		}
		slices.SortStableFunc(rest, func(a, b string) int {
			ca, ya, xa := sortKey(a)
			cb, yb, xb := sortKey(b)
			switch {
			case ca != cb:
				if ca {
					return 1
				}
				return -1
			case ya != yb:
				if ya < yb {
					return -1
				}
				return 1
			case xa < xb:
				return -1
			case xa > xb:
				return 1
			}
			return 0
		})
	}
	for _, id := range order {
		n, _ := g.Node(id)
		d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
		var s Stage
		if n.Type == PApproval {
			s = Stage{Key: n.ID, Label: approvalLabel(n), Status: "pending", Kind: "approval",
				Hint: "In attesa della risposta di chi approva: SLA in pausa"}
			s.Next = append(g.reachable(n.ID, "approved"), g.reachable(n.ID, "rejected")...)
		} else {
			s = Stage{Key: n.ID, Label: d("label"), Status: d("status"), Hint: d("hint"), Swarm: d("kind") == "swarm" || d("swarm") == "yes",
				Auto: d("auto") == "yes", Checklist: List(d("checklist"))}
			if s.Swarm {
				s.Kind = "swarm"
			}
			if len(s.Checklist) > 0 {
				s.Kind = "triage"
			}
			if typ != TypeIncident && typ != TypeProblem {
				// Requests and changes take their priority as it is.
				s.Checklist = slices.DeleteFunc(s.Checklist, func(c string) bool { return c == "priority" })
			}
			s.Require = keep(List(d("require")))
			s.Entry = keep(List(d("entry")))
			s.Show = keep(append(append(List(d("show")), s.Require...), s.Entry...))
			s.AutoCloseDays, _ = strconv.Atoi(d("autoCloseDays"))
			s.Next = g.reachable(n.ID, "")
		}
		allowedNext := []string{}
		for _, k := range s.Next {
			if n, _ := g.Node(k); k != s.Key && n.Type != PConvert && !slices.Contains(allowedNext, k) {
				allowedNext = append(allowedNext, k)
			}
		}
		s.Next = allowedNext
		// Lists are never null in the API, approval stages included.
		for _, l := range []*[]string{&s.Show, &s.Require, &s.Entry, &s.Checklist} {
			if *l == nil {
				*l = []string{}
			}
		}
		w.Stages = append(w.Stages, s)
	}
	return w
}

// TriageChecks names the checks of a triage block.
func TriageChecks() map[string]string { return triageChecks }

// Missing lists what still blocks a ticket from leaving its stage: the
// triage checks not done and the required fields left empty.
func Missing(s Stage, t Ticket, fields []FieldDef) []string {
	out := []string{}
	for _, c := range s.Checklist {
		done := false
		switch c {
		case "ack":
			done = t.Fields["acknowledgedBy"] != ""
		case "category":
			done = t.Category != "" && t.Category != "Altro"
		case "priority":
			done = t.Fields["impact"] != "" && t.Fields["urgency"] != ""
		case "assignee":
			done = t.Assignee != ""
		}
		if !done {
			out = append(out, triageChecks[c])
		}
	}
	return append(out, missingFields(s.Require, t, fields)...)
}

// MissingEntry lists the fields a ticket needs before entering a stage.
func MissingEntry(s Stage, t Ticket, fields []FieldDef) []string {
	return missingFields(s.Entry, t, fields)
}

func missingFields(keys []string, t Ticket, fields []FieldDef) []string {
	out := []string{}
	for _, k := range keys {
		if strings.TrimSpace(t.Fields[k]) != "" {
			continue
		}
		label := k
		for _, d := range fields {
			if d.Key == k {
				label = d.Label
			}
		}
		out = append(out, label)
	}
	return out
}

// AutoRoute follows the process from a block without asking anyone:
// automatic decisions are evaluated, actions are crossed, and the walk ends
// at the first stop. Handle picks the branch out of the first block (the
// answer of an approval). It fails when a block has more than one way out
// or a question for the agent is met.
func (g ProcessGraph) AutoRoute(from, handle string, t Ticket) ([]Step, bool) {
	es := g.Out(from, handle)
	if len(es) != 1 {
		return nil, false
	}
	var path []Step
	id := es[0].Target
	for i := 0; i < 150; i++ {
		n, ok := g.Node(id)
		if !ok {
			return nil, false
		}
		if IsStop(n.Type) {
			return append(path, Step{Node: n}), true
		}
		branch := ""
		if n.Type == PDecision {
			if n.Data["mode"] != "auto" {
				return nil, false
			}
			branch = "no"
			if Evaluate(t, n.Data["field"], n.Data["op"], n.Data["value"]) {
				branch = "yes"
			}
		}
		if n.Type == PSetField {
			if k := n.Data["field"]; k != "priority" && k != "category" {
				t.Fields = maps.Clone(t.Fields)
				if t.Fields == nil {
					t.Fields = map[string]string{}
				}
				t.Fields[k] = n.Data["value"]
			}
		}
		path = append(path, Step{Node: n, Branch: branch})
		next := g.Out(n.ID, branch)
		if len(next) != 1 {
			return nil, false
		}
		id = next[0].Target
	}
	return nil, false
}
