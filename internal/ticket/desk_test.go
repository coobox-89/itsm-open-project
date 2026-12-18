package ticket_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

func TestNormalizeTags(t *testing.T) {
	got, err := ticket.NormalizeTags([]string{" VPN ", "vpn", "", "rete  aziendale", "Stampa"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"VPN", "rete aziendale", "Stampa"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	if _, err := ticket.NormalizeTags([]string{"a,b"}); err == nil {
		t.Fatal("a comma in a tag was accepted")
	}
}

func TestOrganizationTagsAndFilters(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO organizations (tenant_id, name, domains) VALUES ($1, 'Rossi Srl', '{rossi.it}')`, tenant); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role, organization) VALUES ($1, 'Anna Bianchi', 'anna@bianchi.it', 'requester', 'Bianchi Spa')`, tenant)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// The company comes from the directory, then from the domain.
	a, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Dal profilo", Requester: "Anna Bianchi"})
	if err != nil {
		t.Fatal(err)
	}
	if a.Organization != "Bianchi Spa" {
		t.Fatalf("organization from the directory = %q", a.Organization)
	}
	b, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Dal dominio", Requester: "mario@rossi.it", Tags: []string{"vpn", "VPN", "rete"}})
	if err != nil {
		t.Fatal(err)
	}
	if b.Organization != "Rossi Srl" || len(b.Tags) != 2 {
		t.Fatalf("organization %q tags %v", b.Organization, b.Tags)
	}
	page, err := svc.Search(ctx, tenant, ticket.Query{View: "all", Organization: "Rossi Srl"})
	if err != nil || page.Total != 1 || page.Items[0].ID != b.ID {
		t.Fatalf("filter by company: %+v %v", page.Total, err)
	}
	page, err = svc.Search(ctx, tenant, ticket.Query{View: "all", Tag: "rete"})
	if err != nil || page.Total != 1 {
		t.Fatalf("filter by tag: %d %v", page.Total, err)
	}
	page, err = svc.Search(ctx, tenant, ticket.Query{View: "all", Q: "rossi"})
	if err != nil || page.Total != 1 {
		t.Fatalf("search by company: %d %v", page.Total, err)
	}
	// Tags change by replacement and by addition.
	b, err = svc.Update(ctx, tenant, "x", b.ID, ticket.UpdateInput{AddTags: []string{"urgente", "vpn"}})
	if err != nil || len(b.Tags) != 3 {
		t.Fatalf("add tags: %v %v", b.Tags, err)
	}
	if n, err := svc.RenameTag(ctx, tenant, "x", "vpn", "rete"); err != nil || n != 1 {
		t.Fatalf("rename tag: %d %v", n, err)
	}
	b, _ = svc.Get(ctx, tenant, b.ID)
	if len(b.Tags) != 2 {
		t.Fatalf("merged tags = %v", b.Tags)
	}
	tags, err := svc.Tags(ctx, tenant)
	if err != nil || len(tags) != 2 {
		t.Fatalf("tags in use: %v %v", tags, err)
	}
}

func TestLinksAndMerge(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	keep, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Stampante guasta", Requester: "Luca", Tags: []string{"stampa"}})
	if err != nil {
		t.Fatal(err)
	}
	dup, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "La stampante non va", Description: "Dal secondo piano", Requester: "Luca", Tags: []string{"piano2"}})
	if err != nil {
		t.Fatal(err)
	}
	other, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Type: "problem", Title: "Driver stampanti"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddLink(ctx, tenant, "x", dup.ID, ticket.LinkInput{Key: other.Key, Kind: "parent"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AddLink(ctx, tenant, "x", dup.ID, ticket.LinkInput{Key: dup.Key}); err == nil {
		t.Fatal("a ticket was linked to itself")
	}
	got, _ := svc.Get(ctx, tenant, other.ID)
	if len(got.Links) != 1 || got.Links[0].Kind != "child" || got.Links[0].Key != dup.Key {
		t.Fatalf("links seen from the parent: %+v", got.Links)
	}
	if _, err := svc.AddComment(ctx, tenant, "Luca", dup.ID, ticket.CommentInput{Body: "Ancora ferma", FromRequester: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, tenant, "Luca", dup.ID, false, ticket.File{Name: "foto.png", ContentType: "image/png", Data: []byte("png")}); err != nil {
		t.Fatal(err)
	}

	merged, err := svc.Merge(ctx, tenant, "Agente", dup.ID, keep.Key)
	if err != nil {
		t.Fatal(err)
	}
	if merged.ID != keep.ID || len(merged.Comments) < 3 || len(merged.Attachments) != 1 || len(merged.Tags) != 2 {
		t.Fatalf("ticket kept after merge: comments=%d files=%d tags=%v", len(merged.Comments), len(merged.Attachments), merged.Tags)
	}
	if len(merged.Links) != 1 || merged.Links[0].ID != other.ID {
		t.Fatalf("links moved: %+v", merged.Links)
	}
	d, _ := svc.Get(ctx, tenant, dup.ID)
	if d.Status != "closed" || d.MergedInto != keep.Key {
		t.Fatalf("duplicate: status %s mergedInto %q", d.Status, d.MergedInto)
	}
	if _, err := svc.Merge(ctx, tenant, "Agente", dup.ID, keep.Key); err == nil {
		t.Fatal("a ticket was merged twice")
	}
	if _, err := svc.RemoveLink(ctx, tenant, "x", keep.ID, other.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentsOnComments(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	tenant := newTenant(t, pool)
	tk, err := svc.Create(ctx, tenant, "x", ticket.CreateInput{Title: "Con allegati"})
	if err != nil {
		t.Fatal(err)
	}
	a, err := svc.Upload(ctx, tenant, "Giulia", tk.ID, true, ticket.File{Name: "../log.txt", Data: []byte("errore 42")})
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != ".._log.txt" || !a.Pending {
		t.Fatalf("upload: %+v", a)
	}
	got, _ := svc.Get(ctx, tenant, tk.ID)
	if len(got.Attachments) != 0 {
		t.Fatal("a pending file shows on the ticket")
	}
	// Another person cannot send Giulia's draft file.
	if _, err := svc.AddComment(ctx, tenant, "Marco", tk.ID, ticket.CommentInput{Kind: "note", Body: "x", Attachments: []string{a.ID}}); err == nil {
		t.Fatal("someone else's pending file was sent")
	}
	got, err = svc.AddComment(ctx, tenant, "Giulia", tk.ID, ticket.CommentInput{Kind: "note", Attachments: []string{a.ID}})
	if err != nil {
		t.Fatal(err)
	}
	last := got.Comments[len(got.Comments)-1]
	if len(last.Attachments) != 1 || last.Body != "(allegati)" {
		t.Fatalf("comment with file: %+v", last)
	}
	f, data, ticketID, kind, err := svc.Download(ctx, tenant, a.ID)
	if err != nil || string(data) != "errore 42" || ticketID != tk.ID || kind != "note" || f.Pending {
		t.Fatalf("download: %+v %q %s %s %v", f, data, ticketID, kind, err)
	}
	// A file sent with a message stays.
	if err := svc.DeleteAttachment(ctx, tenant, "Giulia", a.ID); !errors.Is(err, ticket.ErrNotFound) {
		t.Fatalf("a sent file was deleted: %v", err)
	}
	big := make([]byte, ticket.MaxAttachment+1)
	if _, err := svc.Upload(ctx, tenant, "Giulia", tk.ID, false, ticket.File{Name: "big.bin", Data: big}); err == nil {
		t.Fatal("a file over the limit was stored")
	}
}
