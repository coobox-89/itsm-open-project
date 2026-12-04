package automation_test

import (
	"context"
	"strings"
	"testing"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// fakeModel answers like a model: JSON for the suggestion, yes or no for a
// question, and text for the rest. It records what it received.
type fakeModel struct{ got []string }

func (f *fakeModel) Name() string   { return "fake" }
func (f *fakeModel) Model() string  { return "fake-1" }
func (f *fakeModel) External() bool { return true }
func (f *fakeModel) Complete(_ context.Context, system, user string) (string, error) {
	f.got = append(f.got, user)
	switch {
	case strings.Contains(system, "SOLO con un oggetto JSON"):
		return `{"summary":"VPN","category":"Rete e VPN","priority":1,"draft":"x","why":"tutta la sede è ferma","sentiment":-0.5}`, nil
	case strings.Contains(system, `"SI" oppure "NO"`):
		if strings.Contains(user, "sede") {
			return "SI - riguarda tutta la sede", nil
		}
		return "NO - un solo utente", nil
	}
	return "Gentile [EMAIL_1], stiamo verificando la VPN. Il service desk", nil
}

func TestAIAgentNodes(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	model := &fakeModel{}
	svc.AI = ai.NewGateway(model)
	ctx := context.Background()
	g := automation.Graph{
		Nodes: []automation.Node{
			{ID: "t", Type: automation.Trigger, Data: map[string]string{"event": "created", "ticketType": "incident"}},
			{ID: "q", Type: automation.AIDecision, Data: map[string]string{"question": "Il guasto blocca più persone?"}},
			{ID: "c", Type: automation.AINode, Data: map[string]string{"task": "triage"}},
			{ID: "d", Type: automation.AINode, Data: map[string]string{"task": "draft", "instructions": "Dai del lei."}},
			{ID: "n", Type: automation.Note, Data: map[string]string{"body": "Motivo: {{ai.answer}}"}},
		},
		Edges: []automation.Edge{
			{ID: "1", Source: "t", Target: "q"},
			{ID: "2", Source: "q", Handle: "yes", Target: "c"},
			{ID: "3", Source: "c", Target: "d"},
			{ID: "4", Source: "q", Handle: "no", Target: "n"},
		},
	}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Agente", Enabled: true, Graph: g}); err != nil {
		t.Fatal(err)
	}
	bad := g
	bad.Nodes = append([]automation.Node{}, g.Nodes...)
	bad.Nodes[2] = automation.Node{ID: "c", Type: automation.AINode, Data: map[string]string{"task": "ask"}}
	if _, err := auto.Save(ctx, tenant, "admin", automation.Automation{Name: "Senza istruzioni", Enabled: true, Graph: bad}); err == nil {
		t.Fatal("ask without instructions accepted")
	}

	big, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "VPN giù", Description: "Tutta la sede non entra, scrivete a capo@rossi.it", Requester: "Anna", Priority: 3})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, big.ID)
	if got.Priority != 1 || got.Category != "Rete e VPN" {
		t.Fatalf("triage not applied: P%d %s", got.Priority, got.Category)
	}
	if len(got.Comments) != 1 || !strings.Contains(got.Comments[0].Body, "Gentile capo@rossi.it") || got.Comments[0].Kind != "note" {
		t.Fatalf("draft = %+v", got.Comments)
	}
	for _, sent := range model.got {
		if strings.Contains(sent, "capo@rossi.it") {
			t.Fatalf("personal data sent to an external model: %s", sent)
		}
	}

	small, _ := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Mouse", Description: "Il mio mouse non va", Requester: "Anna", Priority: 3})
	got, _ = svc.Get(ctx, tenant, small.ID)
	if got.Priority != 3 || len(got.Comments) != 1 || got.Comments[0].Body != "Motivo: NO - un solo utente" {
		t.Fatalf("no branch: P%d %+v", got.Priority, got.Comments)
	}

	// Without a provider the agent stops and says why.
	svc.AI = ai.NewGateway(nil)
	none, _ := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Stampante", Requester: "Anna"})
	runs, _ := auto.Runs(ctx, tenant, "", none.ID, 5)
	if len(runs) != 1 || runs[0].Status != "failed" || !strings.Contains(runs[0].Log[len(runs[0].Log)-1].Message, "non è configurato") {
		t.Fatalf("runs = %+v", runs)
	}

	// The similar tickets come from the full-text index without embeddings.
	res, err := svc.SimilarTickets(ctx, tenant, big.ID, 5)
	if err != nil || res.Method != "text" {
		t.Fatalf("similar = %+v err=%v", res, err)
	}
	other, _ := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "La VPN della sede non funziona", Requester: "Paolo"})
	res, _ = svc.SimilarTickets(ctx, tenant, big.ID, 5)
	if len(res.Items) == 0 || res.Items[0].ID != other.ID {
		t.Fatalf("similar = %+v", res)
	}
}
