package ticket_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

func TestReadyProcesses(t *testing.T) {
	for _, mode := range []string{ticket.ModeITIL, ticket.ModeSwarming} {
		for _, typ := range ticket.Types {
			if err := ticket.ValidateProcess(typ, ticket.DefaultProcess(typ, mode)); err != nil {
				t.Fatalf("%s/%s: %v", mode, typ, err)
			}
			w := ticket.WorkflowFor(typ, mode)
			if w.Initial().Status != "new" || w.Initial().Key != "new" {
				t.Errorf("%s/%s starts in %s (%s)", mode, typ, w.Initial().Key, w.Initial().Status)
			}
			closes := false
			for _, s := range w.Stages {
				for _, n := range s.Next {
					if _, ok := w.Stage(n); !ok {
						t.Errorf("%s/%s: %s leads to unknown stage %s", mode, typ, s.Key, n)
					}
				}
				closes = closes || s.Status == "closed"
				for _, k := range s.Show {
					if !slices.ContainsFunc(w.Fields, func(d ticket.FieldDef) bool { return d.Key == k }) {
						t.Errorf("%s/%s: %s shows %s, not a field of the model", mode, typ, s.Key, k)
					}
				}
			}
			if !closes {
				t.Errorf("%s/%s never closes", mode, typ)
			}
		}
	}

	// The ITIL incident follows the reference flow: triage, the two
	// questions, diagnosis, functional escalation, investigation,
	// resolution and closure after three days.
	inc := ticket.WorkflowFor("incident", ticket.ModeITIL)
	var keys []string
	for _, s := range inc.Stages {
		keys = append(keys, s.Key)
	}
	for _, k := range []string{"new", "triage", "major", "diagnosis", "l2", "waiting", "investigation", "resolved", "closed"} {
		if !slices.Contains(keys, k) {
			t.Errorf("ITIL incident has no %s: %v", k, keys)
		}
	}
	if tr, _ := inc.Stage("triage"); tr.Kind != "triage" || len(tr.Checklist) != 4 {
		t.Errorf("triage = %+v", tr)
	}
	if r, _ := inc.Stage("resolved"); r.AutoCloseDays != 3 || !slices.Contains(r.Entry, "resolutionCode") {
		t.Errorf("resolution = %+v", r)
	}

	// Swarming: no tiers, a swarm, and the swarming fields in place of the
	// support group.
	sw := ticket.WorkflowFor("incident", ticket.ModeSwarming)
	if _, ok := sw.Stage("l2"); ok {
		t.Error("swarming incident has a second level")
	}
	if s, ok := sw.Stage("swarm"); !ok || !s.Swarm {
		t.Errorf("swarming incident has no swarm: %+v", s)
	}
	has := func(w ticket.Workflow, k string) bool {
		return slices.ContainsFunc(w.Fields, func(d ticket.FieldDef) bool { return d.Key == k })
	}
	if !has(inc, "group") || has(inc, "swarmType") || has(sw, "group") || !has(sw, "swarmType") {
		t.Error("fields do not follow the model")
	}
	// Change: CAB in ITIL, peer review in swarming.
	if a, _ := ticket.WorkflowFor("change", ticket.ModeITIL).Stage("approval"); a.Label != "Approvazione del CAB" || a.Kind != "approval" {
		t.Errorf("ITIL change approval = %+v", a)
	}
	if a, _ := ticket.WorkflowFor("change", ticket.ModeSwarming).Stage("approval"); a.Label != "Revisione tra pari" {
		t.Errorf("swarming change approval = %+v", a)
	}
}

func TestValidateProcess(t *testing.T) {
	cases := map[string]func(g *ticket.ProcessGraph){
		"two starts": func(g *ticket.ProcessGraph) {
			g.Nodes = append(g.Nodes, ticket.PNode{ID: "s2", Type: ticket.PStart})
		},
		"decision without no": func(g *ticket.ProcessGraph) {
			g.Edges = slices.DeleteFunc(g.Edges, func(e ticket.PEdge) bool { return e.Source == "d_sr" && e.Handle == "no" })
		},
		"loop of questions": func(g *ticket.ProcessGraph) {
			for i, e := range g.Edges {
				if e.Source == "d_info" && e.Handle == "no" {
					g.Edges[i].Target = "d_func"
				}
			}
		},
		"unknown field": func(g *ticket.ProcessGraph) {
			g.Nodes[1].Data["require"] = "rootCause"
		},
		"unreachable": func(g *ticket.ProcessGraph) {
			g.Nodes = append(g.Nodes, ticket.PNode{ID: "lonely", Type: ticket.PStage, Data: map[string]string{"label": "Sola", "status": "closed"}})
		},
		"bad stage id": func(g *ticket.ProcessGraph) {
			g.Nodes = append(g.Nodes, ticket.PNode{ID: "Fase X", Type: ticket.PStage, Data: map[string]string{"label": "X", "status": "closed"}})
			g.Edges = append(g.Edges, ticket.PEdge{ID: "x", Source: "investigation", Target: "Fase X"})
		},
		"convert to itself": func(g *ticket.ProcessGraph) {
			for i, n := range g.Nodes {
				if n.Type == ticket.PConvert {
					g.Nodes[i].Data["to"] = "incident"
				}
			}
		},
		"approver missing": func(g *ticket.ProcessGraph) {
			g.Nodes = append(g.Nodes, ticket.PNode{ID: "appr", Type: ticket.PApproval, Data: map[string]string{"label": "Ok?"}})
			g.Edges = append(g.Edges, ticket.PEdge{ID: "a1", Source: "investigation", Target: "appr"},
				ticket.PEdge{ID: "a2", Source: "appr", Handle: "approved", Target: "resolved"},
				ticket.PEdge{ID: "a3", Source: "appr", Handle: "rejected", Target: "investigation"})
		},
	}
	for name, mutate := range cases {
		g := ticket.DefaultProcess("incident", ticket.ModeITIL)
		mutate(&g)
		var ve ticket.ValidationError
		if err := ticket.ValidateProcess("incident", g); !errors.As(err, &ve) {
			t.Errorf("%s: got %v, want a validation error", name, err)
		}
	}
}

func TestRoute(t *testing.T) {
	g := ticket.DefaultProcess("incident", ticket.ModeITIL)
	tk := ticket.Ticket{Type: "incident", Priority: 3, Fields: map[string]string{}}
	// From triage the agent answers "is it a service request?"; the major
	// incident check is automatic.
	if _, ok := g.Route("triage", tk, "major", map[string]string{"d_sr": "no"}); ok {
		t.Fatal("reached the major incident procedure without a major incident")
	}
	path, ok := g.Route("triage", tk, "diagnosis", map[string]string{"d_sr": "no"})
	if !ok || len(path) != 3 || path[0].Branch != "no" || path[1].Branch != "no" {
		t.Fatalf("triage → diagnosis: %+v %v", path, ok)
	}
	if _, ok := g.Route("triage", tk, "diagnosis", map[string]string{"d_sr": "yes"}); ok {
		t.Fatal("a service request reached the diagnosis")
	}
	tk.Fields["major"] = "yes"
	if p, ok := g.Route("triage", tk, "major", nil); !ok || p[2].Node.Type != ticket.PNotify {
		t.Fatalf("major incident route: %+v", p)
	}
	// Choosing the target answers the questions on the way.
	if p, ok := g.Route("diagnosis", tk, "waiting", nil); !ok || p[0].Branch != "no" || p[1].Branch != "yes" {
		t.Fatalf("diagnosis → waiting: %+v", p)
	}
	// Change: the type decides automatically.
	chg := ticket.DefaultProcess("change", ticket.ModeITIL)
	std := ticket.Ticket{Type: "change", Fields: map[string]string{"changeType": "standard"}}
	if _, ok := chg.Route("new", std, "assessment", nil); ok {
		t.Fatal("a standard change went to assessment")
	}
	if _, ok := chg.Route("new", std, "scheduled", nil); !ok {
		t.Fatal("a standard change is not pre-approved")
	}
	emerg := ticket.Ticket{Type: "change", Fields: map[string]string{"changeType": "emergency"}}
	if _, ok := chg.Route("assessment", emerg, "ecab", nil); !ok {
		t.Fatal("an emergency change does not go to the ECAB")
	}
	if p, ok := chg.AutoRoute("approval", "rejected", emerg); !ok || p[len(p)-1].Node.ID != "rejected" {
		t.Fatalf("rejected change: %+v", p)
	}
}

func TestFieldsAndPriorityMatrix(t *testing.T) {
	for _, c := range []struct{ i, u, p int }{{1, 1, 1}, {1, 2, 2}, {2, 1, 2}, {2, 2, 3}, {1, 3, 3}, {3, 2, 4}, {3, 3, 4}} {
		if got := ticket.PriorityMatrix(c.i, c.u); got != c.p {
			t.Errorf("impact %d urgency %d: P%d, want P%d", c.i, c.u, got, c.p)
		}
	}
	got, err := ticket.MergeFields("problem", nil, map[string]string{"incidents": "inc-3, inc-8", "knownError": "sì"})
	if err != nil || got["incidents"] != "INC-3, INC-8" || got["knownError"] != "yes" {
		t.Fatalf("merge = %v %v", got, err)
	}
	for _, bad := range []map[string]string{{"impact": "7"}, {"rootCause": "x"}, {"acknowledgedBy": "me"}, {"problem": "abc"}} {
		var ve ticket.ValidationError
		if _, err := ticket.MergeFields("incident", nil, bad); !errors.As(err, &ve) {
			t.Errorf("%v accepted", bad)
		}
	}
}

func withMode(svc *ticket.Service, mode string) *ticket.Service {
	c := *svc
	c.Settings = func(context.Context, string) (ticket.Config, error) {
		return ticket.Config{Calendar: svc.Calendar, Policy: sla.DefaultPolicy(), Weights: xla.DefaultWeights(), Thresholds: xla.DefaultThresholds(), Mode: mode}, nil
	}
	return &c
}

func update(t *testing.T, svc *ticket.Service, tenant, id string, in ticket.UpdateInput) ticket.Ticket {
	t.Helper()
	tk, err := svc.Update(context.Background(), tenant, "Giulia Ferri", id, in)
	if err != nil {
		t.Fatalf("update %+v: %v", in, err)
	}
	return tk
}

func move(t *testing.T, svc *ticket.Service, tenant, id, stage string) ticket.Ticket {
	t.Helper()
	tk := update(t, svc, tenant, id, ticket.UpdateInput{Stage: &stage})
	if tk.Stage != stage {
		t.Fatalf("stage %s, want %s", tk.Stage, stage)
	}
	return tk
}

func refused(t *testing.T, svc *ticket.Service, tenant, id string, in ticket.UpdateInput, want string) {
	t.Helper()
	var ve ticket.ValidationError
	_, err := svc.Update(context.Background(), tenant, "x", id, in)
	if !errors.As(err, &ve) || !strings.Contains(ve.Msg, want) {
		t.Fatalf("%+v: got %v, want an error with %q", in, err, want)
	}
}

func TestITILIncident(t *testing.T) {
	pool, base := setup(t)
	svc := withMode(base, ticket.ModeITIL)
	tenant := newTenant(t, pool)
	ctx := context.Background()

	inc := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Rete giù", Fields: map[string]string{"channel": "phone", "service": "Rete di sede"}})
	if inc.Stage != "new" || !strings.HasPrefix(inc.Key, "INC-") || inc.Fields["channel"] != "phone" {
		t.Fatalf("new incident: %s %s %v", inc.Key, inc.Stage, inc.Fields)
	}
	move(t, svc, tenant, inc.ID, "triage")
	// Triage is done when the ticket is taken in charge, categorised,
	// prioritised and assigned to a group.
	diag := "diagnosis"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &diag}, "Preso in carico")
	got := update(t, svc, tenant, inc.ID, ticket.UpdateInput{Take: true, Category: ptr("Rete"),
		Fields: map[string]string{"impact": "1", "urgency": "2", "group": "Reti"}})
	if got.Assignee != "Giulia Ferri" || got.Fields["acknowledgedBy"] != "Giulia Ferri" || got.Priority != 2 {
		t.Fatalf("after triage: assignee %q fields %v priority %d", got.Assignee, got.Fields, got.Priority)
	}
	move(t, svc, tenant, inc.ID, "diagnosis")
	inv := "investigation"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &inv}, "Sintomi e diagnosi")
	update(t, svc, tenant, inc.ID, ticket.UpdateInput{Fields: map[string]string{"symptoms": "Switch di piano spento"}})
	// The second level needs a reason for the escalation.
	l2 := "l2"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &l2}, "Motivo dell'escalation")
	got = update(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &l2, Fields: map[string]string{"escalationReason": "Serve il fornitore"}})
	if got.Stage != "l2" || got.Status != "in_progress" {
		t.Fatalf("l2: %s %s", got.Stage, got.Status)
	}
	move(t, svc, tenant, inc.ID, "investigation")
	res := "resolved"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &res}, "Codice di chiusura")
	update(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &res, Fields: map[string]string{"resolutionCode": "solved", "resolution": "Switch sostituito"}})
	closed := move(t, svc, tenant, inc.ID, "closed")
	if closed.ResolvedAt == nil || len(closed.History) != 7 || closed.History[3].Label != "Escalation 2° / 3° livello" {
		t.Fatalf("history %+v", closed.History)
	}
	reopen := "investigation"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &reopen}, "non consente")

	// Impact and urgency both high make a P1 major incident.
	major := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Gestionale fermo", Fields: map[string]string{"impact": "1", "urgency": "1"}})
	if major.Priority != 1 || major.Fields["major"] != "yes" {
		t.Fatalf("major: P%d %v", major.Priority, major.Fields)
	}

	// Clients that only know statuses move along the process.
	other := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Stampante"})
	st := "in_progress"
	if got, err := svc.Update(ctx, tenant, "x", other.ID, ticket.UpdateInput{Status: &st}); err != nil || got.Stage != "triage" {
		t.Fatalf("status in_progress: stage %s, err %v", got.Stage, err)
	}
}

func TestChangeAndProblem(t *testing.T) {
	pool, base := setup(t)
	svc := withMode(base, ticket.ModeITIL)
	tenant := newTenant(t, pool)

	chg := mustCreate(t, svc, tenant, ticket.CreateInput{Type: "change", Title: "Aggiornamento firewall",
		Fields: map[string]string{"changeType": "normal", "reason": "Vulnerabilità critica"}})
	if !strings.HasPrefix(chg.Key, "CHG-") || chg.Fields["changeAuthority"] != "cab" {
		t.Fatalf("change %s %v", chg.Key, chg.Fields)
	}
	impl := "implementation"
	refused(t, svc, tenant, chg.ID, ticket.UpdateInput{Stage: &impl}, "non consente")
	assess := "assessment"
	update(t, svc, tenant, chg.ID, ticket.UpdateInput{Stage: &assess})
	appr := "approval"
	refused(t, svc, tenant, chg.ID, ticket.UpdateInput{Stage: &appr}, "Piano di rollback")
	update(t, svc, tenant, chg.ID, ticket.UpdateInput{Fields: map[string]string{"risk": "medium", "implementationPlan": "Aggiorna il firmware", "rollbackPlan": "Firmware precedente"}})
	if got := move(t, svc, tenant, chg.ID, "approval"); got.Status != "pending" {
		t.Fatalf("CAB status %s", got.Status)
	}

	prb := mustCreate(t, svc, tenant, ticket.CreateInput{Type: "problem", Title: "Blocchi ricorrenti", Fields: map[string]string{"source": "reactive", "incidents": "INC-1"}})
	if !strings.HasPrefix(prb.Key, "PRB-") {
		t.Fatalf("problem key %s", prb.Key)
	}
	// Lists can be limited to one type.
	if p := search(t, svc, tenant, ticket.Query{View: "all", Type: "change"}); p.Total != 1 || p.Items[0].ID != chg.ID {
		t.Fatalf("change list: %d", p.Total)
	}
	if p := search(t, svc, tenant, ticket.Query{View: "all", Q: strings.ToLower(prb.Key)}); p.Total != 1 {
		t.Fatalf("search by problem code: %d", p.Total)
	}
}

func TestSwarmingWorkflow(t *testing.T) {
	pool, base := setup(t)
	itil, swarm := withMode(base, ticket.ModeITIL), withMode(base, ticket.ModeSwarming)
	tenant := newTenant(t, pool)
	ctx := context.Background()

	inc := mustCreate(t, swarm, tenant, ticket.CreateInput{Title: "Posta lenta"})
	l2 := "l2"
	refused(t, swarm, tenant, inc.ID, ticket.UpdateInput{Stage: &l2}, "non esiste")
	move(t, swarm, tenant, inc.ID, "triage")
	update(t, swarm, tenant, inc.ID, ticket.UpdateInput{Take: true, Category: ptr("Email"),
		Fields: map[string]string{"impact": "3", "urgency": "2", "swarmType": "dispatch"}})
	got := move(t, swarm, tenant, inc.ID, "swarm")
	if got.Assignee != "Giulia Ferri" {
		t.Fatalf("owner %q, want whoever took charge in triage", got.Assignee)
	}
	var ve ticket.ValidationError
	got, err := swarm.JoinSwarm(ctx, tenant, "Luca Bassi", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"})
	if err != nil || len(got.Swarm) != 1 {
		t.Fatalf("join: %v %+v", err, got.Swarm)
	}
	if _, err := swarm.JoinSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Giulia Ferri"}); !errors.As(err, &ve) {
		t.Fatalf("owner joined as a member: %v", err)
	}
	if got, err := swarm.LeaveSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"}); err != nil || len(got.Swarm) != 0 {
		t.Fatalf("leave: %v %+v", err, got.Swarm)
	}
	if _, err := itil.JoinSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"}); !errors.As(err, &ve) {
		t.Fatalf("swarm used in ITIL mode: %v", err)
	}
	// Switching the model keeps open tickets moving: a stage the other
	// process does not have reads as its first stage with the same status.
	if got, _ := itil.Get(ctx, tenant, inc.ID); got.Stage != "triage" {
		t.Fatalf("swarm ticket in ITIL mode is at %s", got.Stage)
	}
	chg := mustCreate(t, swarm, tenant, ticket.CreateInput{Type: "change", Title: "Patch server"})
	if _, err := swarm.JoinSwarm(ctx, tenant, "x", chg.ID, ticket.SwarmInput{Member: "Luca Bassi"}); !errors.As(err, &ve) {
		t.Fatalf("change got a swarm: %v", err)
	}
}

func TestCustomProcessAndAutoClose(t *testing.T) {
	pool, base := setup(t)
	svc := withMode(base, ticket.ModeITIL)
	tenant := newTenant(t, pool)
	ctx := context.Background()

	old := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Aperto prima della modifica"})
	move(t, svc, tenant, old.ID, "triage")

	// A short incident process: registration, work, resolved, closed. The
	// work stage asks for the symptoms; the registration form shows only the
	// channel.
	g := ticket.ProcessGraph{
		Nodes: []ticket.PNode{
			{ID: "start", Type: ticket.PStart, Data: map[string]string{}},
			{ID: "new", Type: ticket.PStage, Data: map[string]string{"label": "Aperto", "status": "new", "show": "channel"}},
			{ID: "work", Type: ticket.PStage, Data: map[string]string{"label": "In lavorazione", "status": "in_progress", "require": "symptoms"}},
			{ID: "done", Type: ticket.PStage, Data: map[string]string{"label": "Fatto", "status": "resolved", "autoCloseDays": "2"}},
			{ID: "closed", Type: ticket.PStage, Data: map[string]string{"label": "Archiviato", "status": "closed"}},
		},
		Edges: []ticket.PEdge{{ID: "1", Source: "start", Target: "new"}, {ID: "2", Source: "new", Target: "work"},
			{ID: "3", Source: "work", Target: "done"}, {ID: "4", Source: "done", Target: "closed"}},
	}
	w, err := svc.SaveProcess(ctx, tenant, "admin", "incident", ticket.ModeITIL, g)
	if err != nil || !w.Custom || len(w.Stages) != 4 {
		t.Fatalf("save: %v %+v", err, w)
	}
	if w.Stages[0].Show[0] != "channel" || w.Stages[1].Require[0] != "symptoms" {
		t.Fatalf("forms: %+v", w.Stages)
	}
	// The ticket in triage, a stage that no longer exists, reads as the
	// first stage of the same status.
	if got, _ := svc.Get(ctx, tenant, old.ID); got.Stage != "work" || got.History[1].Label != "Triage" {
		t.Fatalf("old ticket at %s, history %+v", got.Stage, got.History)
	}
	inc := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Nuovo processo"})
	move(t, svc, tenant, inc.ID, "work")
	done := "done"
	refused(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &done}, "Sintomi")
	update(t, svc, tenant, inc.ID, ticket.UpdateInput{Stage: &done, Fields: map[string]string{"symptoms": "x"}})

	// Two days after the resolution the ticket closes by itself.
	later := *svc
	later.Now = func() time.Time { return time.Now().Add(49 * time.Hour) }
	if n, err := later.AutoClose(ctx, tenant); err != nil || n != 1 {
		t.Fatalf("auto close: %d %v", n, err)
	}
	if got, _ := svc.Get(ctx, tenant, inc.ID); got.Stage != "closed" || got.Status != "closed" {
		t.Fatalf("after auto close: %s %s", got.Stage, got.Status)
	}

	bad := g
	bad.Edges = bad.Edges[:2]
	var ve ticket.ValidationError
	if _, err := svc.SaveProcess(ctx, tenant, "admin", "incident", ticket.ModeITIL, bad); !errors.As(err, &ve) {
		t.Fatalf("saved an invalid process: %v", err)
	}
	if w, err := svc.ResetProcess(ctx, tenant, "admin", "incident", ticket.ModeITIL); err != nil || w.Custom {
		t.Fatalf("reset: %v", err)
	}
	if w, _ := svc.TenantWorkflow(ctx, tenant, "incident"); w.Custom {
		t.Fatal("reset did not go back to the ready process")
	}

	// Conversion keeps the number and starts the new process.
	conv, err := svc.Convert(ctx, tenant, "x", old.ID, "request")
	if err != nil || conv.Type != "request" || conv.Stage != "new" || !strings.HasPrefix(conv.Key, "REQ-") {
		t.Fatalf("convert: %+v %v", conv, err)
	}
}
