package inbound_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/inbound"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

const multipartMail = "From: \"Mario Rossi\" <Mario.Rossi@Rossi.it>\r\n" +
	"To: assistenza@msp.it\r\n" +
	"Subject: =?ISO-8859-1?Q?La_stampante_non_funziona_pi=F9?=\r\n" +
	"Message-ID: <abc123@rossi.it>\r\n" +
	"Date: Fri, 04 Dec 2026 10:00:00 +0100\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=XX\r\n\r\n" +
	"--XX\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n\r\n" +
	"<html><head><style>p{color:red}</style></head><body><p>Buongiorno,<br>la stampante del <b>2° piano</b> è ferma.</p><p>Grazie</p></body></html>\r\n" +
	"--XX\r\n" +
	"Content-Type: text/plain; name=\"errore.txt\"\r\n" +
	"Content-Disposition: attachment; filename=\"errore.txt\"\r\n\r\n" +
	"codice E42\r\n" +
	"--XX--\r\n"

func TestParse(t *testing.T) {
	m, err := inbound.Parse([]byte(multipartMail))
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "mario.rossi@rossi.it" || m.FromName != "Mario Rossi" || m.MessageID != "abc123@rossi.it" {
		t.Fatalf("headers: %+v", m)
	}
	if m.Subject != "La stampante non funziona più" {
		t.Fatalf("subject %q", m.Subject)
	}
	if !strings.Contains(m.Text, "la stampante del 2° piano è ferma.") || strings.Contains(m.Text, "color") || strings.Contains(m.Text, "<") {
		t.Fatalf("text %q", m.Text)
	}
	if len(m.Files) != 1 || m.Files[0].Name != "errore.txt" || strings.TrimSpace(string(m.Files[0].Data)) != "codice E42" {
		t.Fatalf("files %+v", m.Files)
	}
	if m.Auto {
		t.Fatal("a person's message marked automatic")
	}
	auto, _ := inbound.Parse([]byte("From: a@b.it\r\nAuto-Submitted: auto-replied\r\nSubject: Fuori ufficio\r\n\r\nSono in ferie"))
	if !auto.Auto {
		t.Fatal("out of office not recognised")
	}
}

func TestStripQuote(t *testing.T) {
	in := "Confermo, ora funziona.\n\nIl giorno ven 4 dic 2026 alle 10:00 Service Desk <sd@msp.it> ha scritto:\n> Buongiorno\n> abbiamo risolto"
	if got := inbound.StripQuote(in); got != "Confermo, ora funziona." {
		t.Fatalf("got %q", got)
	}
	in = "Thanks!\nOn Fri, Dec 4, 2026 at 10:00 AM Desk wrote:\n> hi"
	if got := inbound.StripQuote(in); got != "Thanks!" {
		t.Fatalf("got %q", got)
	}
	if got := inbound.StripQuote("> solo citazione"); got != "> solo citazione" {
		t.Fatalf("a message made only of quotes lost its text: %q", got)
	}
}

type fakeBox struct {
	msgs []inbound.Raw
	read []string
}

func (f *fakeBox) Fetch(context.Context, int) ([]inbound.Raw, error) { return f.msgs, nil }
func (f *fakeBox) MarkRead(_ context.Context, ref string) error {
	f.read = append(f.read, ref)
	return nil
}
func (f *fakeBox) Close() error { return nil }

func setup(t *testing.T) (*pgxpool.Pool, *ticket.Service, string) {
	t.Helper()
	url := os.Getenv("ITSM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("ITSM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	cal, _ := sla.DefaultItalianCalendar()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	tenant := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(ctx, pool, tenant, "mail "+tenant[:8]); err != nil {
		t.Fatal(err)
	}
	return pool, &ticket.Service{Pool: pool, Calendar: cal, Policy: sla.DefaultPolicy(), AI: ai.NewGateway(nil), Now: time.Now}, tenant
}

func TestImportOpensAndAnswers(t *testing.T) {
	pool, tickets, tenant := setup(t)
	ctx := context.Background()
	box, err := secret.New("test-key-test-key-test-key-test-key-0123")
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeBox{}
	svc := &inbound.Service{Pool: pool, Tickets: tickets, Secrets: box, Own: []string{"assistenza@msp.it"},
		Connect: func(context.Context, inbound.Mailbox, string, bool) (inbound.Fetcher, error) { return fake, nil }}
	if err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO organizations (tenant_id, name, domains) VALUES ($1, 'Rossi Srl', '{rossi.it}')`, tenant); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role) VALUES ($1, 'Giulia Agente', 'giulia@msp.it', 'agent')`, tenant)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	mb, err := svc.SaveMailbox(ctx, tenant, "admin", inbound.Mailbox{Name: "Assistenza", Kind: "imap", Host: "imap.msp.it", Username: "assistenza@msp.it",
		Secret: "pw", TicketType: "incident", AddSenders: true, Active: true, TLS: true})
	if err != nil {
		t.Fatal(err)
	}
	if mb.HasSecret != true || mb.Secret != "" || mb.Port != 993 {
		t.Fatalf("mailbox saved: %+v", mb)
	}
	if _, err := svc.SaveFilter(ctx, tenant, "admin", inbound.Filter{Name: "Stampanti", Field: "subject", Op: "contains", Value: "stampante",
		SetCategory: "Stampa", SetPriority: 2, AddTags: []string{"stampa"}, Active: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SaveFilter(ctx, tenant, "admin", inbound.Filter{Name: "Newsletter", Field: "from", Op: "ends_with", Value: "@news.example", Ignore: true, Active: true}); err != nil {
		t.Fatal(err)
	}

	fake.msgs = []inbound.Raw{
		{Ref: "1", Data: []byte(multipartMail)},
		{Ref: "2", Data: []byte(multipartMail)}, // the same message twice
		{Ref: "3", Data: []byte("From: offerte@news.example\r\nMessage-ID: <n1@news>\r\nSubject: Promo\r\n\r\nSconti")},
		{Ref: "4", Data: []byte("From: assistenza@msp.it\r\nMessage-ID: <own@msp>\r\nSubject: Aggiornamento\r\n\r\nloop")},
	}
	n, err := svc.Check(ctx, tenant, mb.ID)
	if err != nil || n != 1 {
		t.Fatalf("first check imported %d: %v", n, err)
	}
	if len(fake.read) != 4 {
		t.Fatalf("messages marked read: %v", fake.read)
	}
	page, err := tickets.Search(ctx, tenant, ticket.Query{View: "all"})
	if err != nil || page.Total != 1 {
		t.Fatalf("tickets: %d %v", page.Total, err)
	}
	tk, _ := tickets.Get(ctx, tenant, page.Items[0].ID)
	if tk.Title != "La stampante non funziona più" || tk.Channel != "email" || tk.Category != "Stampa" || tk.Priority != 2 ||
		tk.Organization != "Rossi Srl" || len(tk.Tags) != 1 || len(tk.Attachments) != 1 || tk.Requester != "Mario Rossi" {
		t.Fatalf("ticket from email: %+v", tk)
	}

	// The sender joined the directory, so the desk can write back.
	var role, org string
	if err := db.InTenant(ctx, pool, tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT role, organization FROM people WHERE email = 'mario.rossi@rossi.it'`).Scan(&role, &org)
	}); err != nil || role != "requester" || org != "Rossi Srl" {
		t.Fatalf("sender in the directory: %s %s %v", role, org, err)
	}

	// A reply with the code in the subject goes to the ticket; the agent's
	// reply by email is the agent's.
	reply := "From: Mario Rossi <mario.rossi@rossi.it>\r\nMessage-ID: <r1@rossi.it>\r\nSubject: R: Aggiornamento su " + tk.Key +
		": stampante\r\n\r\nOra funziona, grazie.\r\n\r\nIl giorno 4 dic 2026 Service Desk ha scritto:\r\n> abbiamo sostituito il toner\r\n"
	agent := "From: giulia@msp.it\r\nMessage-ID: <r2@msp.it>\r\nSubject: Re: [" + tk.Key + "] stampante\r\n\r\nPerfetto, chiudo.\r\n"
	fake.msgs, fake.read = []inbound.Raw{{Ref: "5", Data: []byte(reply)}, {Ref: "6", Data: []byte(agent)}}, nil
	if n, err := svc.Check(ctx, tenant, mb.ID); err != nil || n != 2 {
		t.Fatalf("replies imported %d: %v", n, err)
	}
	tk, _ = tickets.Get(ctx, tenant, tk.ID)
	if len(tk.Comments) < 2 {
		t.Fatalf("comments: %+v", tk.Comments)
	}
	var fromReq, fromAgent bool
	for _, c := range tk.Comments {
		fromReq = fromReq || (c.Author == "Mario Rossi" && c.Body == "Ora funziona, grazie." && c.Channel == "email")
		fromAgent = fromAgent || (c.Author == "Giulia Agente" && c.Body == "Perfetto, chiudo.")
	}
	if !fromReq || !fromAgent {
		t.Fatalf("replies not threaded: %+v", tk.Comments)
	}
	log, err := svc.Log(ctx, tenant, 10)
	if err != nil || len(log) != 5 {
		t.Fatalf("log: %d %v", len(log), err)
	}
	outcomes := map[string]int{}
	for _, e := range log {
		outcomes[e.Outcome]++
	}
	if outcomes["created"] != 1 || outcomes["appended"] != 2 || outcomes["ignored"] != 2 {
		t.Fatalf("outcomes %v", outcomes)
	}
	list, _ := svc.Mailboxes(ctx, tenant)
	if list[0].Imported != 3 || list[0].LastCheckAt == nil || list[0].LastError != "" {
		t.Fatalf("mailbox status: %+v", list[0])
	}
}
