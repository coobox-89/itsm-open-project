package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// The process engine moves tickets through the process of their type: it
// checks that the stage is complete, follows the decisions, runs the
// actions on the way (approvals, emails, notifications, assignments,
// conversions, linked tickets) and records every step as a run.

// Move applies an update from the ticket page. Field and owner changes are
// saved; a new stage is reached through the process, running its actions.
func (s *Service) Move(ctx context.Context, tenantID, actor, id string, in ticket.UpdateInput) (ticket.Ticket, error) {
	target := ""
	if in.Stage != nil {
		target = *in.Stage
	}
	plain := in
	plain.Stage, plain.Answers = nil, nil
	if target == "" && in.Status != nil {
		t, err := s.Tickets.Get(ctx, tenantID, id)
		if err != nil {
			return ticket.Ticket{}, err
		}
		if *in.Status != t.Status {
			wf, err := s.Tickets.TenantWorkflow(ctx, tenantID, t.Type)
			if err != nil {
				return ticket.Ticket{}, err
			}
			next, ok := wf.ByStatus(t.Stage, *in.Status)
			if !ok {
				return ticket.Ticket{}, ticket.ValidationError{Msg: "il processo non consente di passare a questo stato dalla fase attuale"}
			}
			target = next.Key
		}
	}
	plain.Status = nil
	t, err := s.Tickets.Update(ctx, tenantID, actor, id, plain)
	if err != nil {
		return ticket.Ticket{}, err
	}
	if target == "" || target == t.Stage {
		// New fields may complete a stage that moves on by itself.
		return s.autoAdvance(ctx, tenantID, t, 0)
	}
	return s.advance(ctx, tenantID, actor, t, target, in.Answers, 0)
}

func (s *Service) advance(ctx context.Context, tenantID, actor string, t ticket.Ticket, target string, answers map[string]string, depth int) (ticket.Ticket, error) {
	wf, err := s.Tickets.TenantWorkflow(ctx, tenantID, t.Type)
	if err != nil {
		return ticket.Ticket{}, err
	}
	cur, ok := wf.Stage(t.Stage)
	if !ok {
		return ticket.Ticket{}, ticket.ValidationError{Msg: "la fase attuale non esiste più nel processo"}
	}
	if cur.Kind == "approval" {
		return ticket.Ticket{}, ticket.ValidationError{Msg: "il ticket aspetta un'approvazione: prosegue quando chi approva risponde"}
	}
	dest, _ := wf.Graph.Node(target)
	if !ticket.IsStop(dest.Type) {
		return ticket.Ticket{}, ticket.ValidationError{Msg: fmt.Sprintf("la fase %q non esiste nel processo %s", target, wf.Label)}
	}
	route, ok := wf.Graph.Route(t.Stage, t, target, answers)
	if !ok {
		label := dest.Data["label"]
		return ticket.Ticket{}, ticket.ValidationError{Msg: fmt.Sprintf("il processo %s non consente di passare da %s a %s", wf.Label, cur.Label, label)}
	}
	if miss := ticket.Missing(cur, t, wf.Fields); len(miss) > 0 {
		return ticket.Ticket{}, ticket.ValidationError{Msg: fmt.Sprintf("completa la fase %s: %s", cur.Label, strings.Join(miss, ", "))}
	}
	if next, ok := wf.Stage(target); ok && dest.Type == ticket.PStage {
		sim := simulate(t, route)
		if miss := ticket.MissingEntry(next, sim, wf.Fields); len(miss) > 0 {
			return ticket.Ticket{}, ticket.ValidationError{Msg: fmt.Sprintf("per passare a %s servono: %s", next.Label, strings.Join(miss, ", "))}
		}
	}
	rs, err := s.startProcessRun(ctx, tenantID, wf, t, actor, cur.Label)
	if err != nil {
		return ticket.Ticket{}, err
	}
	out := s.runRoute(ctx, rs, actor, t, route)
	if err := s.saveRun(ctx, rs, rs.lastNode); err != nil {
		return ticket.Ticket{}, err
	}
	if out.ID == "" {
		return ticket.Ticket{}, errors.New("process run lost the ticket")
	}
	if rs.landError != nil {
		return ticket.Ticket{}, rs.landError
	}
	return s.autoAdvance(ctx, tenantID, out, depth+1)
}

// simulate applies the set_field actions of a route to a copy of the
// ticket, to check what the destination stage needs.
func simulate(t ticket.Ticket, route []ticket.Step) ticket.Ticket {
	sim := t
	sim.Fields = map[string]string{}
	for k, v := range t.Fields {
		sim.Fields[k] = v
	}
	for _, st := range route {
		if st.Node.Type == ticket.PSetField {
			if k := st.Node.Data["field"]; k != "priority" && k != "category" {
				sim.Fields[k] = st.Node.Data["value"]
			}
		}
	}
	return sim
}

// autoAdvance moves a ticket on by itself when its stage asks for it and is
// complete, and the way out needs no answer.
func (s *Service) autoAdvance(ctx context.Context, tenantID string, t ticket.Ticket, depth int) (ticket.Ticket, error) {
	if depth > 6 {
		return t, nil
	}
	wf, err := s.Tickets.TenantWorkflow(ctx, tenantID, t.Type)
	if err != nil {
		return t, err
	}
	cur, ok := wf.Stage(t.Stage)
	if !ok || !cur.Auto || len(ticket.Missing(cur, t, wf.Fields)) > 0 {
		return t, nil
	}
	route, ok := wf.Graph.AutoRoute(t.Stage, "", t)
	if !ok {
		return t, nil
	}
	dest := route[len(route)-1].Node
	if next, ok := wf.Stage(dest.ID); ok && dest.Type == ticket.PStage && len(ticket.MissingEntry(next, simulate(t, route), wf.Fields)) > 0 {
		return t, nil
	}
	return s.advance(ctx, tenantID, "Processo "+wf.Label, t, dest.ID, nil, depth)
}

func (s *Service) startProcessRun(ctx context.Context, tenantID string, wf ticket.Workflow, t ticket.Ticket, actor, from string) (*runState, error) {
	name := "Processo " + wf.Label
	rs := &runState{tenant: tenantID, auto: Automation{Name: name}, ticketID: t.ID, vars: map[string]string{}, process: true}
	rs.log = append(rs.log, LogEntry{At: s.now(), Node: t.Stage, Label: from, OK: true, Message: "avanzamento chiesto da " + actor})
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO automation_runs (tenant_id, automation_id, process, ticket_id, status, node, started_at, updated_at)
			VALUES ($1, NULL, $2, $3, 'running', $4, $5, $5) RETURNING id`, tenantID, wf.Type, t.ID, t.Stage, s.now()).Scan(&rs.id)
	})
	rs.lastNode = t.Stage
	return rs, err
}

func (rs *runState) addP(s *Service, n ticket.PNode, ok bool, msg string) {
	label := n.Data["label"]
	if label == "" {
		label = processNodeName[n.Type]
	}
	rs.log = append(rs.log, LogEntry{At: s.now(), Node: n.ID, Label: label, OK: ok, Message: msg})
	rs.lastNode = n.ID
	if !ok {
		rs.failed = true
	}
}

var processNodeName = map[string]string{
	ticket.PStage: "Fase", ticket.PDecision: "Condizione", ticket.PApproval: "Approvazione", ticket.PEmail: "Email",
	ticket.PNotify: "Notifica", ticket.PAssign: "Assegna", ticket.PSetField: "Imposta campo", ticket.PNote: "Nota",
	ticket.PConvert: "Converti", ticket.PCreate: "Apri ticket collegato",
}

// runRoute runs the actions of a route and lands the ticket on its last
// block. An action that fails is logged and does not stop the ticket: the
// people working it see the failure in the run.
func (s *Service) runRoute(ctx context.Context, rs *runState, actor string, t ticket.Ticket, route []ticket.Step) ticket.Ticket {
	// The engine checked the requirements of the whole route; its own
	// changes do not start the event automations a second time.
	quiet := ticket.Quiet(ctx)
	rs.actor = actor
	for _, st := range route {
		n := st.Node
		d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
		if cur, err := s.Tickets.Get(quiet, rs.tenant, t.ID); err == nil {
			t = cur
		}
		switch n.Type {
		case ticket.PDecision:
			answer := map[string]string{"yes": "sì", "no": "no"}[st.Branch]
			how := "risposta dell'agente"
			if d("mode") == "auto" {
				how = "verifica automatica"
			}
			rs.addP(s, n, true, fmt.Sprintf("%s (%s)", answer, how))

		case ticket.PStage:
			moved, err := s.Tickets.Update(ticket.ByEngine(ctx), rs.tenant, actor, t.ID, ticket.UpdateInput{Stage: &n.ID})
			if err != nil {
				rs.addP(s, n, false, err.Error())
				rs.landError = err
				return t
			}
			rs.addP(s, n, true, "fase: "+d("label"))
			return moved

		case ticket.PApproval:
			name, email, err := s.resolvePerson(ctx, rs.tenant, d("approver"), t)
			if err == nil {
				err = s.askApproval(ctx, rs, Node{ID: n.ID, Type: ApprovalNode, Data: map[string]string{
					"label": d("label"), "approverName": name, "approverEmail": email, "message": n.Data["message"]}}, t)
			}
			if err != nil {
				rs.addP(s, n, false, err.Error())
				rs.landError = ticket.ValidationError{Msg: "approvazione non avviata: " + err.Error()}
				return t
			}
			moved, err := s.Tickets.Update(ticket.ByEngine(ctx), rs.tenant, actor, t.ID, ticket.UpdateInput{Stage: &n.ID})
			if err != nil {
				rs.addP(s, n, false, err.Error())
				rs.landError = err
				return t
			}
			rs.waiting = true
			label := name
			if label == "" {
				label = email
			}
			rs.addP(s, n, true, "approvazione chiesta a "+label)
			return moved

		case ticket.PConvert:
			to := d("to")
			conv, err := s.Tickets.Convert(ctx, rs.tenant, actor, t.ID, to)
			if err != nil {
				rs.addP(s, n, false, err.Error())
				rs.landError = err
				return t
			}
			rs.addP(s, n, true, fmt.Sprintf("convertito in %s: ora è %s", conv.Type, conv.Key))
			_, _ = s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: "note",
				Body: fmt.Sprintf("Convertito da %s in %s: prosegue con il processo del nuovo tipo.", t.Key, conv.Key)})
			if next, err := s.autoAdvance(ctx, rs.tenant, conv, 1); err == nil {
				return next
			}
			return conv

		default:
			msg, err := s.processAction(ctx, rs, n, t)
			if err != nil {
				rs.addP(s, n, false, err.Error())
			} else {
				rs.addP(s, n, true, msg)
			}
		}
	}
	return t
}

// processAction runs one action block of a process.
func (s *Service) processAction(ctx context.Context, rs *runState, n ticket.PNode, t ticket.Ticket) (string, error) {
	quiet := ticket.Quiet(ctx)
	d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
	switch n.Type {
	case ticket.PEmail:
		_, to, err := s.resolvePerson(ctx, rs.tenant, d("to"), t)
		if err != nil {
			return "", err
		}
		status, err := s.sendEmail(ctx, rs.tenant, t.ID, to, render(d("subject"), t, rs.vars, s.PublicURL), render(n.Data["body"], t, rs.vars, s.PublicURL))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("email a %s (%s)", to, status), nil

	case ticket.PNotify:
		to := d("to")
		var recipients []string
		if to == "agents" {
			list, err := s.agentEmails(ctx, rs.tenant)
			if err != nil {
				return "", err
			}
			recipients = list
		} else {
			_, email, err := s.resolvePerson(ctx, rs.tenant, to, t)
			if err != nil {
				return "", err
			}
			recipients = []string{email}
		}
		for _, r := range recipients {
			if err := s.notify(ctx, rs.tenant, r, render(d("message"), t, rs.vars, s.PublicURL), t.Key+" · "+t.Title, "#/ticket/"+t.ID); err != nil {
				return "", err
			}
		}
		return "notifica a " + strings.Join(recipients, ", "), nil

	case ticket.PAssign:
		in := ticket.UpdateInput{}
		parts := []string{}
		if who := d("assignee"); who != "" {
			switch who {
			case "requester":
				who = t.Requester
			case "actor":
				// Whoever moved the ticket here; a workflow is not a person.
				who = rs.actor
				if who == "" || strings.HasPrefix(who, "Processo ") || strings.HasPrefix(who, "Workflow ") {
					who = t.Assignee
				}
			}
			in.Assignee = &who
			parts = append(parts, "a "+who)
		}
		if g := d("group"); g != "" {
			if _, err := ticket.MergeFields(t.Type, nil, map[string]string{"group": g}); err == nil {
				in.Fields = map[string]string{"group": g}
				parts = append(parts, "al gruppo "+g)
			}
		}
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, in); err != nil {
			return "", err
		}
		return "assegnato " + strings.Join(parts, " e "), nil

	case ticket.PSetField:
		in := ticket.UpdateInput{}
		switch k := d("field"); k {
		case "priority":
			p, _ := strconv.Atoi(d("value"))
			in.Priority = &p
		case "category":
			c := d("value")
			in.Category = &c
		default:
			in.Fields = map[string]string{k: d("value")}
		}
		if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, in); err != nil {
			return "", err
		}
		return d("field") + ": " + d("value"), nil

	case ticket.PNote:
		body := render(n.Data["body"], t, rs.vars, s.PublicURL)
		if _, err := s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: "note", Body: body}); err != nil {
			return "", err
		}
		return "nota aggiunta", nil

	case ticket.PCreate:
		typ := d("ticketType")
		in := ticket.CreateInput{
			Type: typ, Title: render(d("title"), t, rs.vars, s.PublicURL), Requester: t.Requester, Category: t.Category,
			Priority: t.Priority, Assignee: t.Assignee,
			Description: fmt.Sprintf("Aperto dal processo di %s \"%s\".\n\n%s", t.Key, t.Title, t.Description),
		}
		if len([]rune(in.Title)) > 300 {
			in.Title = string([]rune(in.Title)[:300])
		}
		if k := d("backField"); k != "" {
			in.Fields = map[string]string{k: t.Key}
		}
		created, err := s.Tickets.Create(ctx, rs.tenant, s.actor(rs), in)
		if err != nil {
			return "", err
		}
		_ = s.Tickets.SetSystemField(quiet, rs.tenant, created.ID, "origin", t.Key)
		if k := d("linkField"); k != "" {
			val := created.Key
			if old := t.Fields[k]; old != "" && fieldKind(t, k) == ticket.KindTickets {
				val = old + ", " + created.Key
			}
			if _, err := s.Tickets.Update(quiet, rs.tenant, s.actor(rs), t.ID, ticket.UpdateInput{Fields: map[string]string{k: val}}); err != nil {
				return "", err
			}
		}
		_, _ = s.Tickets.AddComment(quiet, rs.tenant, s.actor(rs), t.ID, ticket.CommentInput{Kind: "note", Body: "Aperto " + created.Key + ": " + created.Title})
		return "aperto " + created.Key, nil
	}
	return "", fmt.Errorf("blocco %q non eseguibile", n.Type)
}

func fieldKind(t ticket.Ticket, key string) string {
	for _, d := range ticket.Fields(t.Type, ticket.ModeITIL) {
		if d.Key == key {
			return d.Kind
		}
	}
	return ""
}

// resolvePerson turns a recipient of a block into a name and an address:
// "requester", "assignee", "admin" (the first administrator), "field:key"
// (the person named in a field of the ticket) or an address.
func (s *Service) resolvePerson(ctx context.Context, tenantID, who string, t ticket.Ticket) (string, string, error) {
	who = strings.TrimSpace(who)
	if who == "manager" {
		// The manager of the requester, from the directory; without one the
		// first administrator decides, as before managers were recorded.
		var manager string
		_ = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT manager FROM people WHERE (lower(name) = lower($1) OR lower(email) = lower($1)) AND active
				ORDER BY manager = '' LIMIT 1`, strings.TrimSpace(t.Requester)).Scan(&manager)
		})
		if manager = strings.TrimSpace(manager); manager != "" && !strings.EqualFold(manager, t.Requester) {
			email, err := s.resolveEmail(ctx, tenantID, manager, t)
			if err == nil {
				return manager, email, nil
			}
			slog.Warn("manager without address", "manager", manager, "err", err)
		}
		who = "admin"
	}
	switch {
	case who == "admin":
		var name, email string
		err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT name, email FROM people WHERE role = 'admin' AND active ORDER BY created_at, name LIMIT 1`).Scan(&name, &email)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", errors.New("nessun amministratore attivo in rubrica")
		}
		return name, email, err
	case strings.HasPrefix(who, "field:"):
		key := strings.TrimPrefix(who, "field:")
		v := strings.TrimSpace(t.Fields[key])
		if v == "" {
			return "", "", fmt.Errorf("il campo %s del ticket è vuoto", key)
		}
		email, err := s.resolveEmail(ctx, tenantID, v, t)
		return v, email, err
	case who == "requester" || who == "assignee":
		email, err := s.resolveEmail(ctx, tenantID, who, t)
		if err != nil {
			return "", "", err
		}
		name := t.Requester
		if who == "assignee" {
			name = t.Assignee
		}
		return name, email, nil
	}
	email := strings.ToLower(who)
	var name string
	_ = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT name FROM people WHERE lower(email) = $1 LIMIT 1`, email).Scan(&name)
	})
	return name, email, nil
}

func (s *Service) agentEmails(ctx context.Context, tenantID string) ([]string, error) {
	var out []string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT email FROM people WHERE role IN ('admin', 'agent') AND active ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err == nil && len(out) == 0 {
		err = errors.New("nessun agente attivo in rubrica")
	}
	return out, err
}

// resumeProcess goes on from an approval of a process once it is answered.
func (s *Service) resumeProcess(ctx context.Context, tenantID, runID, node, status, comment, by string) error {
	rs := &runState{id: runID, tenant: tenantID, vars: map[string]string{}, process: true}
	var raw []byte
	var typ string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT process, ticket_id, log FROM automation_runs WHERE id = $1`, runID).Scan(&typ, &rs.ticketID, &raw)
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &rs.log); err != nil {
		return err
	}
	t, err := s.Tickets.Get(ticket.Quiet(ctx), tenantID, rs.ticketID)
	if err != nil {
		return err
	}
	wf, err := s.Tickets.TenantWorkflow(ctx, tenantID, t.Type)
	if err != nil {
		return err
	}
	rs.auto = Automation{Name: "Processo " + wf.Label}
	word := map[string]string{"approved": "approvata", "rejected": "respinta"}[status]
	rs.vars["approval.decision"] = word
	rs.vars["approval.comment"] = comment
	rs.vars["approval.by"] = by
	note := fmt.Sprintf("Approvazione %s da %s.", word, by)
	if comment != "" {
		note += "\nCommento: " + comment
	}
	_, _ = s.Tickets.AddComment(ticket.Quiet(ctx), tenantID, s.actor(rs), rs.ticketID, ticket.CommentInput{Kind: "note", Body: note})
	n, ok := wf.Graph.Node(node)
	if !ok || t.Stage != node {
		// The process changed, or the ticket moved on meanwhile: record the
		// answer and stop here.
		rs.log = append(rs.log, LogEntry{At: s.now(), Node: node, Label: "Approvazione", OK: false, Message: word + " da " + by + ", ma il ticket non è più in attesa di questa approvazione"})
		return s.saveRun(ctx, rs, node)
	}
	rs.addP(s, n, true, fmt.Sprintf("%s da %s", word, by))
	route, ok := wf.Graph.AutoRoute(node, status, t)
	if !ok {
		rs.addP(s, n, false, "il processo non indica come proseguire dopo la risposta")
		return s.saveRun(ctx, rs, node)
	}
	out := s.runRoute(ctx, rs, s.actor(rs), t, route)
	if err := s.saveRun(ctx, rs, rs.lastNode); err != nil {
		return err
	}
	if rs.landError == nil {
		if _, err := s.autoAdvance(ctx, tenantID, out, 1); err != nil {
			slog.Warn("process auto advance", "ticket", out.ID, "err", err)
		}
	}
	return nil
}
