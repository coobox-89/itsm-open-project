package automation

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// AI agents as workflow steps. An "ai" node does a task on the ticket
// (triage, summary, draft or sent reply, free instructions); an
// "ai_decision" node answers a yes/no question about the ticket and the
// flow follows the answer. Every call is in the AI decision log.

// AI node types.
const (
	AINode     = "ai"
	AIDecision = "ai_decision"
)

// AITasks are the tasks of an AI node.
var AITasks = map[string]string{
	"triage":  "Classifica: categoria e priorità",
	"summary": "Riassunto in una nota interna",
	"draft":   "Bozza di risposta in una nota interna",
	"reply":   "Risposta inviata al richiedente",
	"ask":     "Istruzioni libere: risultato in una nota",
}

// AgentVersion identifies the prompts of the workflow agents.
const AgentVersion = "workflow-agent/2026-12-04"

func validateAI(n Node) error {
	d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
	switch n.Type {
	case AINode:
		if _, ok := AITasks[d("task")]; !ok {
			return invalid(n, "scegli cosa deve fare l'assistente")
		}
		if d("task") == "ask" && d("instructions") == "" {
			return invalid(n, "scrivi le istruzioni per l'assistente")
		}
	case AIDecision:
		if d("question") == "" {
			return invalid(n, "scrivi la domanda a cui l'assistente risponde sì o no")
		}
	}
	if len(n.Data["instructions"]) > 2000 || len(n.Data["question"]) > 500 {
		return invalid(n, "istruzioni troppo lunghe")
	}
	return nil
}

func (s *Service) execAI(ctx context.Context, rs *runState, n Node, t ticket.Ticket) (branch string, stop bool) {
	quiet := ticket.Quiet(ctx)
	d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
	gw := s.Tickets.Gateway(ctx, rs.tenant)
	extra := ""
	if d("instructions") != "" {
		extra = "\nIstruzioni del service desk: " + d("instructions")
	}
	fail := func(err error) (string, bool) {
		rs.add(s, n, false, err.Error())
		return "", true
	}
	log := func(feature string, meta ai.Meta, out any) {
		if _, err := s.Tickets.LogAI(ctx, rs.tenant, t.ID, feature, meta, out); err != nil {
			rs.add(s, n, false, "registro AI: "+err.Error())
		}
	}

	if n.Type == AIDecision {
		system := `Sei l'assistente di un service desk IT. Leggi il ticket e rispondi alla domanda solo con "SI" oppure "NO",
seguiti da un trattino e da una frase che spiega perché.` + extra
		out, meta, err := gw.Ask(ctx, AgentVersion, system, "Domanda: "+d("question")+"\n\n"+ticket.Transcript(t, 8000))
		if err != nil {
			return fail(err)
		}
		log("workflow.decision", meta, map[string]string{"question": d("question"), "answer": out})
		yes := strings.HasPrefix(strings.ToUpper(strings.TrimLeft(out, " *\"'")), "S")
		rs.vars["ai.answer"] = out
		if yes {
			rs.add(s, n, true, "l'assistente risponde sì: "+out)
			return "yes", false
		}
		rs.add(s, n, true, "l'assistente risponde no: "+out)
		return "no", false
	}

	switch d("task") {
	case "triage":
		sug, meta, err := gw.Suggest(ctx, ai.TicketInput{Title: t.Title, Description: t.Description, Requester: t.Requester, Categories: s.categories(ctx, rs.tenant)})
		log("workflow.triage", meta, sug)
		if err != nil {
			rs.add(s, n, true, "provider non raggiungibile: classificazione con regole locali")
		}
		cat, prio := sug.Category, sug.Priority
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, ticket.UpdateInput{Category: &cat, Priority: &prio}); err != nil {
			return fail(err)
		}
		rs.vars["ai.answer"] = sug.Why
		rs.add(s, n, true, fmt.Sprintf("categoria %s, priorità P%d: %s", cat, prio, sug.Why))

	case "summary":
		out, err := s.Tickets.Summarize(ctx, rs.tenant, t.ID)
		if err != nil {
			return fail(err)
		}
		rs.vars["ai.answer"] = out
		if _, err := s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: "note", Body: "Riassunto dell'assistente:\n" + out}); err != nil {
			return fail(err)
		}
		rs.add(s, n, true, "riassunto aggiunto come nota")

	case "draft", "reply", "ask":
		system := `Sei l'assistente di un service desk IT italiano. Scrivi una risposta cortese e concreta al richiedente,
in italiano, firmata "Il service desk". Non promettere nulla che non sia nel ticket e non inventare fatti.` + extra
		if d("task") == "ask" {
			system = "Sei l'assistente di un service desk IT. Esegui le istruzioni sul ticket e rispondi in italiano, in modo conciso." + extra
		}
		out, meta, err := gw.Ask(ctx, AgentVersion, system, ticket.Transcript(t, 10000))
		if err != nil {
			return fail(err)
		}
		log("workflow."+d("task"), meta, map[string]string{"text": out})
		rs.vars["ai.answer"] = out
		kind, body, what := "note", "", ""
		switch d("task") {
		case "draft":
			body, what = "Bozza di risposta proposta dall'assistente (da rivedere prima di inviarla):\n\n"+out, "bozza aggiunta come nota"
		case "reply":
			kind, body, what = "reply", out, "risposta inviata al richiedente"
		default:
			body, what = "Risultato dell'assistente:\n"+out, "risultato aggiunto come nota"
		}
		if _, err := s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: kind, Body: body}); err != nil {
			return fail(err)
		}
		rs.add(s, n, true, what)
	}
	return "", false
}

// categories are the category names of the tenant, for the classification.
func (s *Service) categories(ctx context.Context, tenantID string) []string {
	var out []string
	_ = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name FROM categories WHERE active ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out
}
