package inbound

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Import turns one raw message into a ticket or a reply. It reports
// whether the message was imported (false for duplicates and ignored ones).
func (s *Service) Import(ctx context.Context, tenantID string, mb Mailbox, raw []byte) (bool, error) {
	m, err := Parse(raw)
	if err != nil {
		id := "sha-" + string(hashOf(raw))
		_, _ = s.claim(ctx, tenantID, mb.ID, id, "", "")
		s.finish(ctx, tenantID, id, "failed", "messaggio illeggibile: "+err.Error(), "")
		return false, err
	}
	claimed, err := s.claim(ctx, tenantID, mb.ID, m.MessageID, m.From, m.Subject)
	if err != nil || !claimed {
		return false, err
	}
	if reason := s.skip(m); reason != "" {
		s.finish(ctx, tenantID, m.MessageID, "ignored", reason, "")
		return false, nil
	}
	filters, err := s.Filters(ctx, tenantID)
	if err != nil {
		s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), "")
		return false, err
	}
	plan := newPlan(mb)
	for _, f := range filters {
		if !f.Active || !f.matches(m) {
			continue
		}
		if f.Ignore {
			s.finish(ctx, tenantID, m.MessageID, "ignored", "filtro "+f.Name, "")
			return false, nil
		}
		plan.apply(f)
	}

	if key := ticket.KeyPattern.FindString(m.Subject); key != "" {
		if t, err := s.Tickets.ByKey(ctx, tenantID, key); err == nil {
			return s.reply(ctx, tenantID, m, t)
		}
	}
	return s.open(ctx, tenantID, mb, m, plan)
}

func (s *Service) skip(m Message) string {
	if m.From == "" {
		return "mittente mancante"
	}
	for _, own := range s.Own {
		if own != "" && strings.EqualFold(own, m.From) {
			return "inviato dalla piattaforma stessa"
		}
	}
	local := strings.SplitN(m.From, "@", 2)[0]
	if m.Auto || local == "mailer-daemon" || local == "postmaster" || strings.HasPrefix(local, "noreply") || strings.HasPrefix(local, "no-reply") {
		return "risposta automatica o messaggio di sistema"
	}
	return ""
}

func (s *Service) claim(ctx context.Context, tenantID, mailboxID, messageID, sender, subject string) (bool, error) {
	var mbID *string
	if mailboxID != "" {
		mbID = &mailboxID
	}
	claimed := false
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO inbound_emails (tenant_id, mailbox_id, message_id, sender, subject, outcome, note, received_at)
			VALUES ($1, $2, $3, $4, $5, 'failed', 'in elaborazione', $6) ON CONFLICT (tenant_id, message_id) DO NOTHING`,
			tenantID, mbID, truncate(messageID, 500), truncate(sender, 300), truncate(subject, 300), s.now())
		claimed = err == nil && tag.RowsAffected() == 1
		return err
	})
	return claimed, err
}

func (s *Service) finish(ctx context.Context, tenantID, messageID, outcome, note, ticketID string) {
	var tid *string
	if ticketID != "" {
		tid = &ticketID
	}
	_ = db.InTenant(context.WithoutCancel(ctx), s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE inbound_emails SET outcome = $2, note = $3, ticket_id = $4 WHERE message_id = $1`,
			truncate(messageID, 500), outcome, truncate(note, 500), tid)
		return err
	})
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// sender is who wrote the message, as the directory knows them.
type sender struct {
	name, role, organization string
	known                    bool
}

func (s *Service) lookup(ctx context.Context, tenantID string, m Message) (sender, error) {
	var p sender
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT name, role, organization FROM people WHERE lower(email) = $1 ORDER BY active DESC LIMIT 1`, m.From).
			Scan(&p.name, &p.role, &p.organization)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		p.known = err == nil
		return err
	})
	return p, err
}

func displayName(m Message) string {
	n := strings.TrimSpace(strings.Trim(m.FromName, `"'`))
	if n == "" || strings.Contains(n, "@") {
		n = strings.SplitN(m.From, "@", 2)[0]
	}
	if utf8.RuneCountInString(n) > 120 {
		n = string([]rune(n)[:120])
	}
	return n
}

// reply adds the message to its ticket: from the requester (or a
// colleague in copy) it is a requester reply, from an agent it is the
// agent's reply.
func (s *Service) reply(ctx context.Context, tenantID string, m Message, t ticket.Ticket) (bool, error) {
	p, err := s.lookup(ctx, tenantID, m)
	if err != nil {
		s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), t.ID)
		return false, err
	}
	author := m.From
	if p.known {
		author = p.name
	}
	staff := p.known && (p.role == "agent" || p.role == "admin")
	body := StripQuote(m.Text)
	if body == "" {
		body = "(messaggio senza testo)"
	}
	if len(body) > 20000 {
		body = truncate(body, 19990) + "…"
	}
	in := ticket.CommentInput{Kind: "reply", Body: body, Channel: "email", FromRequester: !staff, Files: keepFiles(m.Files)}
	if _, err := s.Tickets.AddComment(ctx, tenantID, author, t.ID, in); err != nil {
		s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), t.ID)
		return false, err
	}
	s.finish(ctx, tenantID, m.MessageID, "appended", "risposta aggiunta a "+t.Key, t.ID)
	return true, nil
}

// keepFiles drops what cannot be stored (too large) instead of failing
// the whole message.
func keepFiles(in []ticket.File) []ticket.File {
	out := []ticket.File{}
	for _, f := range in {
		if len(f.Data) <= ticket.MaxAttachment && len(f.Data) > 0 {
			out = append(out, f)
		}
		if len(out) == 20 {
			break
		}
	}
	return out
}

// plan is what a new ticket gets, from the mailbox and then the filters.
type plan struct {
	typ, category, assignee, organization string
	priority                              int
	tags                                  []string
}

func newPlan(mb Mailbox) *plan { return &plan{typ: mb.TicketType, category: mb.Category} }

func (p *plan) apply(f Filter) {
	if f.SetType != "" {
		p.typ = f.SetType
	}
	if f.SetCategory != "" {
		p.category = f.SetCategory
	}
	if f.SetPriority > 0 {
		p.priority = f.SetPriority
	}
	if f.SetAssignee != "" {
		p.assignee = f.SetAssignee
	}
	if f.SetOrganization != "" {
		p.organization = f.SetOrganization
	}
	p.tags = append(p.tags, f.AddTags...)
}

func (f Filter) matches(m Message) bool {
	var got []string
	switch f.Field {
	case "from":
		got = []string{m.From, m.FromName}
	case "to":
		got = m.To
	case "subject":
		got = []string{m.Subject}
	case "body":
		got = []string{m.Text}
	}
	v := strings.ToLower(f.Value)
	anyOf := func(pred func(string) bool) bool {
		for _, g := range got {
			if pred(strings.ToLower(g)) {
				return true
			}
		}
		return false
	}
	switch f.Op {
	case "contains":
		return anyOf(func(g string) bool { return strings.Contains(g, v) })
	case "not_contains":
		return !anyOf(func(g string) bool { return strings.Contains(g, v) })
	case "equals":
		return anyOf(func(g string) bool { return strings.TrimSpace(g) == v })
	case "ends_with":
		return anyOf(func(g string) bool { return strings.HasSuffix(strings.TrimSpace(g), v) })
	}
	return false
}

// open creates the ticket of a new message. An unknown sender joins the
// directory as a requester (of the company owning the domain) when the
// mailbox allows it, so the replies of the desk reach them by email.
func (s *Service) open(ctx context.Context, tenantID string, mb Mailbox, m Message, pl *plan) (bool, error) {
	p, err := s.lookup(ctx, tenantID, m)
	if err != nil {
		s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), "")
		return false, err
	}
	requester := m.From
	if p.known {
		requester = p.name
	} else if mb.AddSenders {
		name, err := s.addSender(ctx, tenantID, m)
		if err != nil {
			s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), "")
			return false, err
		}
		requester = name
	}
	title := cleanSubject(m.Subject)
	if title == "" {
		title = "(senza oggetto)"
	}
	if utf8.RuneCountInString(title) > 300 {
		title = string([]rune(title)[:299]) + "…"
	}
	desc := m.Text
	if len(desc) > 50000 {
		desc = truncate(desc, 49990) + "…"
	}
	in := ticket.CreateInput{Type: pl.typ, Title: title, Description: desc, Requester: requester, Category: pl.category,
		Priority: pl.priority, Assignee: pl.assignee, Organization: pl.organization, Tags: pl.tags, Channel: "email", Files: keepFiles(m.Files)}
	t, err := s.Tickets.Create(ctx, tenantID, requester, in)
	if err != nil {
		s.finish(ctx, tenantID, m.MessageID, "failed", err.Error(), "")
		return false, err
	}
	s.finish(ctx, tenantID, m.MessageID, "created", "aperto "+t.Key, t.ID)
	return true, nil
}

func (s *Service) addSender(ctx context.Context, tenantID string, m Message) (string, error) {
	name := displayName(m)
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		org, err := ticket.OrganizationForEmail(ctx, tx, m.From)
		if err != nil {
			return err
		}
		// Two people may share a display name: the address tells them apart.
		var taken bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM people WHERE lower(name) = lower($1))`, name).Scan(&taken); err != nil {
			return err
		}
		if taken {
			name = truncate(name+" ("+m.From+")", 120)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO people (tenant_id, name, email, role, team, active, organization) VALUES ($1, $2, $3, 'requester', '', true, $4)
			ON CONFLICT (tenant_id, email) DO NOTHING`, tenantID, name, m.From, org); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, "email", "person.saved", "person", m.From, map[string]any{"name": name, "role": "requester", "from": "email"})
	})
	return name, err
}
