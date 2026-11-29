package ticket_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

func TestWorkflowDefinitions(t *testing.T) {
	for _, mode := range []string{ticket.ModeITIL, ticket.ModeSwarming} {
		for _, w := range ticket.Workflows(mode) {
			if w.Initial().Status != "new" {
				t.Errorf("%s/%s starts in %s", mode, w.Type, w.Initial().Status)
			}
			done := false
			for _, s := range w.Stages {
				for _, n := range s.Next {
					if _, ok := w.Stage(n); !ok {
						t.Errorf("%s/%s: %s leads to unknown stage %s", mode, w.Type, s.Key, n)
					}
				}
				done = done || s.Status == "closed"
			}
			if !done {
				t.Errorf("%s/%s never closes", mode, w.Type)
			}
		}
	}
	// Swarming removes tiers only from incidents and service requests.
	itil, sw := ticket.WorkflowFor("incident", ticket.ModeITIL), ticket.WorkflowFor("incident", ticket.ModeSwarming)
	if _, ok := itil.Stage("l2"); !ok {
		t.Fatal("ITIL incident has no second level")
	}
	if s, _ := sw.Stage("l2"); s.Key != "swarm" {
		t.Fatalf("swarming maps l2 to %q", s.Key)
	}
	for _, typ := range []string{"problem", "change"} {
		a, b := ticket.WorkflowFor(typ, ticket.ModeITIL), ticket.WorkflowFor(typ, ticket.ModeSwarming)
		if len(a.Stages) != len(b.Stages) {
			t.Fatalf("%s differs between modes", typ)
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

func move(t *testing.T, svc *ticket.Service, tenant, id, stage string) ticket.Ticket {
	t.Helper()
	tk, err := svc.Update(context.Background(), tenant, "Giulia Ferri", id, ticket.UpdateInput{Stage: &stage})
	if err != nil {
		t.Fatalf("move to %s: %v", stage, err)
	}
	if tk.Stage != stage {
		t.Fatalf("stage %s, want %s", tk.Stage, stage)
	}
	return tk
}

func TestITILWorkflows(t *testing.T) {
	pool, base := setup(t)
	svc := withMode(base, ticket.ModeITIL)
	tenant := newTenant(t, pool)
	ctx := context.Background()

	inc := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Rete giù"})
	if inc.Stage != "new" || !strings.HasPrefix(inc.Key, "INC-") {
		t.Fatalf("new incident: %s %s", inc.Key, inc.Stage)
	}
	move(t, svc, tenant, inc.ID, "l1")
	got := move(t, svc, tenant, inc.ID, "l2")
	if got.Status != "in_progress" {
		t.Fatalf("second level status %s", got.Status)
	}
	if got := move(t, svc, tenant, inc.ID, "waiting"); got.SLA.State != "paused" {
		t.Fatalf("waiting does not pause the SLA: %s", got.SLA.State)
	}
	move(t, svc, tenant, inc.ID, "resolved")
	closed := move(t, svc, tenant, inc.ID, "closed")
	if closed.ResolvedAt == nil || len(closed.History) != 6 || closed.History[2].Stage != "l2" || closed.History[2].Label != "Secondo livello" {
		t.Fatalf("history %+v", closed.History)
	}
	var ve ticket.ValidationError
	reopen := "l1"
	if _, err := svc.Update(ctx, tenant, "x", inc.ID, ticket.UpdateInput{Stage: &reopen}); !errors.As(err, &ve) {
		t.Fatalf("a closed incident reopened: %v", err)
	}

	// A change cannot skip approval, and its code is CHG.
	chg := mustCreate(t, svc, tenant, ticket.CreateInput{Type: "change", Title: "Aggiornamento firewall"})
	if !strings.HasPrefix(chg.Key, "CHG-") {
		t.Fatalf("change key %s", chg.Key)
	}
	move(t, svc, tenant, chg.ID, "assessment")
	impl := "implementation"
	if _, err := svc.Update(ctx, tenant, "x", chg.ID, ticket.UpdateInput{Stage: &impl}); !errors.As(err, &ve) {
		t.Fatalf("change skipped approval: %v", err)
	}
	for _, s := range []string{"approval", "scheduled", "implementation", "review", "closed"} {
		move(t, svc, tenant, chg.ID, s)
	}

	prb := mustCreate(t, svc, tenant, ticket.CreateInput{Type: "problem", Title: "Blocchi ricorrenti"})
	if !strings.HasPrefix(prb.Key, "PRB-") {
		t.Fatalf("problem key %s", prb.Key)
	}
	move(t, svc, tenant, prb.ID, "analysis")
	move(t, svc, tenant, prb.ID, "known_error")

	// A service request waits for approval with the SLA paused, or is rejected.
	req := mustCreate(t, svc, tenant, ticket.CreateInput{Type: "service_request", Title: "Nuovo monitor"})
	if req.Type != "request" || !strings.HasPrefix(req.Key, "REQ-") {
		t.Fatalf("service request %s %s", req.Type, req.Key)
	}
	if got := move(t, svc, tenant, req.ID, "approval"); got.Status != "pending" {
		t.Fatalf("approval status %s", got.Status)
	}
	if got := move(t, svc, tenant, req.ID, "rejected"); got.Status != "closed" {
		t.Fatalf("rejected status %s", got.Status)
	}

	// Clients that only know statuses move along the workflow.
	other := mustCreate(t, svc, tenant, ticket.CreateInput{Title: "Stampante"})
	st := "in_progress"
	if got, err := svc.Update(ctx, tenant, "x", other.ID, ticket.UpdateInput{Status: &st}); err != nil || got.Stage != "l1" {
		t.Fatalf("status in_progress: stage %s, err %v", got.Stage, err)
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
	var ve ticket.ValidationError
	if _, err := swarm.Update(ctx, tenant, "x", inc.ID, ticket.UpdateInput{Stage: &l2}); !errors.As(err, &ve) {
		t.Fatalf("swarming allowed a tier: %v", err)
	}
	got := move(t, swarm, tenant, inc.ID, "swarm")
	if got.Assignee != "Giulia Ferri" {
		t.Fatalf("owner %q, want whoever sent it to the swarm", got.Assignee)
	}
	got, err := swarm.JoinSwarm(ctx, tenant, "Luca Bassi", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"})
	if err != nil || len(got.Swarm) != 1 {
		t.Fatalf("join: %v %+v", err, got.Swarm)
	}
	if _, err := swarm.JoinSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Giulia Ferri"}); !errors.As(err, &ve) {
		t.Fatalf("owner joined as a member: %v", err)
	}
	if got, _ := swarm.JoinSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"}); len(got.Swarm) != 1 {
		t.Fatalf("joined twice: %+v", got.Swarm)
	}
	if got, err := swarm.LeaveSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"}); err != nil || len(got.Swarm) != 0 {
		t.Fatalf("leave: %v %+v", err, got.Swarm)
	}
	if _, err := itil.JoinSwarm(ctx, tenant, "x", inc.ID, ticket.SwarmInput{Member: "Luca Bassi"}); !errors.As(err, &ve) {
		t.Fatalf("swarm used in ITIL mode: %v", err)
	}

	// Switching the model keeps open tickets moving: the swarm stage reads
	// as first level in ITIL, and a second-level ticket as swarm.
	if got, _ := itil.Get(ctx, tenant, inc.ID); got.Stage != "l1" {
		t.Fatalf("swarm ticket in ITIL mode is at %s", got.Stage)
	}
	move(t, itil, tenant, inc.ID, "l2")
	if got, _ := swarm.Get(ctx, tenant, inc.ID); got.Stage != "swarm" {
		t.Fatalf("second-level ticket in swarming mode is at %s", got.Stage)
	}
	move(t, swarm, tenant, inc.ID, "resolved")

	// Problems and changes are ITIL in both modes.
	chg := mustCreate(t, swarm, tenant, ticket.CreateInput{Type: "change", Title: "Patch server"})
	move(t, swarm, tenant, chg.ID, "assessment")
	if _, err := swarm.JoinSwarm(ctx, tenant, "x", chg.ID, ticket.SwarmInput{Member: "Luca Bassi"}); !errors.As(err, &ve) {
		t.Fatalf("change got a swarm: %v", err)
	}
}
