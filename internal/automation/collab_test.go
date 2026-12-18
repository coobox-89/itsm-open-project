package automation_test

import (
	"context"
	"strings"
	"testing"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Followers and people mentioned with @ hear about a ticket once; the
// checklist and who is looking at the ticket work alongside.
func TestFollowMentionsPresenceChecklist(t *testing.T) {
	_, svc, auto, tenant := setup(t)
	addPeople(t, auto, tenant)
	svc.Notify = auto.SystemNotify
	ctx := context.Background()

	tpl, err := svc.SaveChecklistTemplate(ctx, tenant, "Giulia Ferri", ticket.ChecklistTemplate{
		Name: "Nuovo dipendente", TicketType: ticket.TypeRequest, Items: []string{"Account", " ", "Portatile", "Badge"}, Auto: true,
	})
	if err != nil || len(tpl.Items) != 3 {
		t.Fatalf("template = %+v err=%v", tpl, err)
	}
	if _, err := svc.SaveChecklistTemplate(ctx, tenant, "x", ticket.ChecklistTemplate{Name: "Nuovo dipendente", Items: []string{"a"}}); err == nil {
		t.Fatal("duplicate template name accepted")
	}

	req, err := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Type: ticket.TypeRequest, Title: "Arriva Paolo", Requester: "Anna Rossi"})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc.Get(ctx, tenant, req.ID)
	if len(got.Checklist) != 3 || got.Checklist[0].Text != "Account" || got.Checklist[2].Text != "Badge" {
		t.Fatalf("auto checklist = %+v", got.Checklist)
	}
	inc, _ := svc.Create(ctx, tenant, "Anna Rossi", ticket.CreateInput{Title: "VPN giù", Requester: "Anna Rossi"})
	if got, _ := svc.Get(ctx, tenant, inc.ID); len(got.Checklist) != 0 {
		t.Fatalf("incident got the request checklist: %+v", got.Checklist)
	}

	item, err := svc.CheckItem(ctx, tenant, "Luca Bassi", got.Checklist[0].ID, true)
	if err != nil || !item.Done || item.DoneBy != "Luca Bassi" || item.DoneAt == nil {
		t.Fatalf("checked = %+v err=%v", item, err)
	}
	list, err := svc.AddChecklist(ctx, tenant, "Luca Bassi", req.ID, []string{"Telefono"})
	if err != nil || len(list) != 4 || list[3].Text != "Telefono" {
		t.Fatalf("added = %+v err=%v", list, err)
	}
	if list, err = svc.ApplyTemplate(ctx, tenant, "Luca Bassi", inc.ID, tpl.ID); err != nil || len(list) != 3 {
		t.Fatalf("applied = %+v err=%v", list, err)
	}
	if err := svc.DeleteItem(ctx, tenant, list[0].ID); err != nil {
		t.Fatal(err)
	}

	// Luca follows the incident; Giulia is mentioned in a note.
	if f, err := svc.Follow(ctx, tenant, "Luca Bassi", inc.ID, true); err != nil || len(f) != 1 {
		t.Fatalf("follow = %v err=%v", f, err)
	}
	if _, err := svc.AddComment(ctx, tenant, "Mario Neri", inc.ID, ticket.CommentInput{Kind: "note", Body: "@giulia ferri puoi guardare il firewall? @Giulia"}); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(ctx, tenant, inc.ID)
	if strings.Join(got.Followers, ",") != "Luca Bassi,Giulia Ferri" {
		t.Fatalf("followers = %v", got.Followers)
	}
	notes, _, _ := auto.Notifications(ctx, tenant, "giulia.ferri@example.com")
	if len(notes) != 1 || !strings.Contains(notes[0].Title, "ti ha menzionato su "+inc.Key) {
		t.Fatalf("giulia = %+v", notes)
	}
	notes, _, _ = auto.Notifications(ctx, tenant, "luca.bassi@example.com")
	if len(notes) != 1 || !strings.Contains(notes[0].Title, "nota su "+inc.Key) {
		t.Fatalf("luca = %+v", notes)
	}
	// The author of a change does not hear about it.
	if _, err := svc.AddComment(ctx, tenant, "Luca Bassi", inc.ID, ticket.CommentInput{Kind: "note", Body: "ci guardo io"}); err != nil {
		t.Fatal(err)
	}
	if notes, _, _ = auto.Notifications(ctx, tenant, "luca.bassi@example.com"); len(notes) != 1 {
		t.Fatalf("luca heard about his own note: %+v", notes)
	}
	if notes, _, _ = auto.Notifications(ctx, tenant, "giulia.ferri@example.com"); len(notes) != 2 {
		t.Fatalf("giulia as follower = %+v", notes)
	}
	if f, _ := svc.Follow(ctx, tenant, "Luca Bassi", inc.ID, false); len(f) != 1 || f[0] != "Giulia Ferri" {
		t.Fatalf("unfollow = %v", f)
	}

	// Two agents on the same ticket see each other.
	if v, err := svc.Presence(ctx, tenant, "Luca Bassi", inc.ID, false); err != nil || len(v) != 0 {
		t.Fatalf("alone = %+v err=%v", v, err)
	}
	v, _ := svc.Presence(ctx, tenant, "Giulia Ferri", inc.ID, true)
	if len(v) != 1 || v[0].Person != "Luca Bassi" || v[0].Editing {
		t.Fatalf("giulia sees = %+v", v)
	}
	v, _ = svc.Presence(ctx, tenant, "Luca Bassi", inc.ID, false)
	if len(v) != 1 || v[0].Person != "Giulia Ferri" || !v[0].Editing {
		t.Fatalf("luca sees = %+v", v)
	}
	_ = svc.Leave(ctx, tenant, "Giulia Ferri", inc.ID)
	if v, _ = svc.Presence(ctx, tenant, "Luca Bassi", inc.ID, false); len(v) != 0 {
		t.Fatalf("after leave = %+v", v)
	}
}
