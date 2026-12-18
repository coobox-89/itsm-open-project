// Package automation runs the workflows drawn in the visual editor: a
// trigger on a ticket event, conditions that branch, and actions that
// change the ticket, write to people or wait for an approval.
package automation

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Graph is the drawing saved by the editor, in the shape the canvas uses.
type Graph struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

// Node is one step. Data holds its settings as text fields.
type Node struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Position Position          `json:"position"`
	Data     map[string]string `json:"data"`
}

// Position is where the node sits on the canvas.
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Edge joins the output of a node (Handle names the branch of conditions
// and approvals) to the next node.
type Edge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Handle string `json:"sourceHandle,omitempty"`
	Target string `json:"target"`
}

// Node types.
const (
	Trigger      = "trigger"
	Condition    = "condition"
	ApprovalNode = "approval"
	Email        = "email"
	Notify       = "notify"
	SetStage     = "set_stage"
	SetField     = "set_field"
	Assign       = "assign"
	Note         = "note"
)

// Branches of the nodes that have more than one way out.
var branches = map[string][]string{Condition: {"yes", "no"}, ApprovalNode: {"approved", "rejected"}, AIDecision: {"yes", "no"}}

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

func invalid(n Node, format string, args ...any) error {
	label := n.Data["label"]
	if label == "" {
		label = n.Type
	}
	return ValidationError{fmt.Sprintf("nodo %q: %s", label, fmt.Sprintf(format, args...))}
}

var conditionFields = map[string]bool{"type": true, "priority": true, "category": true, "requester": true, "title": true, "stage": true}
var conditionOps = map[string]bool{"eq": true, "neq": true, "lte": true, "gte": true, "contains": true}

// Validate checks that the graph can run: one trigger, known node types
// with their settings, edges between existing nodes, no loops.
func (g Graph) Validate() error {
	if len(g.Nodes) > 100 || len(g.Edges) > 200 {
		return ValidationError{"il workflow è troppo grande (massimo 100 nodi)"}
	}
	byID := map[string]Node{}
	triggers := 0
	for _, n := range g.Nodes {
		if n.ID == "" {
			return ValidationError{"un nodo non ha identificativo"}
		}
		if _, dup := byID[n.ID]; dup {
			return ValidationError{"due nodi hanno lo stesso identificativo"}
		}
		byID[n.ID] = n
		d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
		switch n.Type {
		case Trigger:
			triggers++
			if !triggerEvents[d("event")] {
				return invalid(n, "scegli l'evento che avvia il workflow")
			}
			if d("event") == EventIdle {
				if h, err := strconv.Atoi(d("hours")); err != nil || h < 1 || h > 24*90 {
					return invalid(n, "indica dopo quante ore senza attività (da 1 a 2160)")
				}
			}
		case Condition:
			if !conditionFields[d("field")] || !conditionOps[d("op")] {
				return invalid(n, "scegli campo e confronto")
			}
			if d("field") == "priority" {
				if v, err := strconv.Atoi(d("value")); err != nil || v < 1 || v > 4 {
					return invalid(n, "la priorità va da 1 a 4")
				}
			}
		case ApprovalNode:
			if _, err := mail.ParseAddress(d("approverEmail")); err != nil {
				return invalid(n, "indica l'email di chi approva")
			}
		case Email:
			if d("to") == "" || d("subject") == "" {
				return invalid(n, "indica destinatario e oggetto")
			}
			if to := d("to"); to != "requester" && to != "assignee" {
				if _, err := mail.ParseAddress(to); err != nil {
					return invalid(n, "destinatario non valido")
				}
			}
		case Notify:
			if d("to") == "" || d("message") == "" {
				return invalid(n, "indica destinatario e messaggio")
			}
		case SetStage:
			if d("stage") == "" {
				return invalid(n, "scegli la fase")
			}
		case SetField:
			switch d("field") {
			case "priority":
				if v, err := strconv.Atoi(d("value")); err != nil || v < 1 || v > 4 {
					return invalid(n, "la priorità va da 1 a 4")
				}
			case "category":
				if d("value") == "" {
					return invalid(n, "scegli la categoria")
				}
			default:
				return invalid(n, "scegli il campo da cambiare")
			}
		case Assign:
			if d("assignee") == "" {
				return invalid(n, "scegli a chi assegnare")
			}
		case Note:
			if d("body") == "" {
				return invalid(n, "scrivi il testo della nota")
			}
		case AINode, AIDecision:
			if err := validateAI(n); err != nil {
				return err
			}
		default:
			return ValidationError{fmt.Sprintf("tipo di nodo sconosciuto: %q", n.Type)}
		}
	}
	if triggers != 1 {
		return ValidationError{"il workflow deve avere un solo nodo di avvio"}
	}
	out := map[string][]string{}
	for _, e := range g.Edges {
		src, ok1 := byID[e.Source]
		_, ok2 := byID[e.Target]
		if !ok1 || !ok2 {
			return ValidationError{"un collegamento punta a un nodo che non esiste"}
		}
		if byID[e.Target].Type == Trigger {
			return ValidationError{"il nodo di avvio non può ricevere collegamenti"}
		}
		if bs, ok := branches[src.Type]; ok {
			okHandle := false
			for _, b := range bs {
				okHandle = okHandle || e.Handle == b
			}
			if !okHandle {
				return invalid(src, "collega le uscite %s", strings.Join(bs, " e "))
			}
		}
		out[e.Source] = append(out[e.Source], e.Target)
	}
	// Loops would run forever: the graph must be acyclic.
	state := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		switch state[id] {
		case 1:
			return false
		case 2:
			return true
		}
		state[id] = 1
		for _, next := range out[id] {
			if !visit(next) {
				return false
			}
		}
		state[id] = 2
		return true
	}
	for id := range byID {
		if !visit(id) {
			return ValidationError{"il workflow contiene un ciclo: ogni percorso deve arrivare a una fine"}
		}
	}
	return nil
}

func (g Graph) node(id string) (Node, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

func (g Graph) trigger() Node {
	for _, n := range g.Nodes {
		if n.Type == Trigger {
			return n
		}
	}
	return Node{}
}

// next lists the nodes reached from a node through a branch ("" for nodes
// with a single way out).
func (g Graph) next(id, handle string) []Node {
	var out []Node
	for _, e := range g.Edges {
		if e.Source == id && (handle == "" || e.Handle == handle) {
			if n, ok := g.node(e.Target); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// triggerEvents are the ticket events a workflow can start from.
var triggerEvents = map[string]bool{
	ticket.EventCreated: true, ticket.EventStageChanged: true, ticket.EventAssigned: true,
	ticket.EventCommented: true, ticket.EventSLAAtRisk: true, ticket.EventSLABreached: true,
	EventIdle: true,
}

// EventIdle starts a workflow on an open ticket untouched for some hours
// (the trigger's "hours"), optionally only in one stage: reminders to the
// requester who does not answer, escalations, automatic closing.
const EventIdle = "idle"
