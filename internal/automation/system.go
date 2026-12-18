package automation

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// The platform tells people what concerns them without any workflow drawn:
// the requester hears that the ticket arrived, every public reply and the
// resolution; the assignee hears about assignments, the requester's replies
// and SLA breaches. Workflows add to these messages, they do not replace them.

// Mutes says which emails the tenant switched off.
type Mutes struct{ Requester, Agents bool }

// SystemNotify sends the built-in messages for a ticket event. It never
// fails the change that raised it: problems are only logged.
func (s *Service) SystemNotify(ctx context.Context, tenantID string, ev ticket.Event) {
	ctx = context.WithoutCancel(ctx)
	var mutes Mutes
	if s.Mutes != nil {
		mutes = s.Mutes(ctx, tenantID)
	}
	t := ev.Ticket
	link := "#/ticket/" + t.ID
	url := strings.TrimRight(s.PublicURL, "/") + "/" + link
	same := func(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) }
	// told keeps one message per person for an event: an assignee who
	// follows the ticket and is mentioned hears about it once.
	told := map[string]bool{strings.ToLower(strings.TrimSpace(ev.Actor)): true}
	defer s.tellFollowers(ctx, tenantID, ev, told)

	toRequester := func(subject, body string) {
		if mutes.Requester || strings.TrimSpace(t.Requester) == "" {
			return
		}
		email, err := s.resolveEmail(ctx, tenantID, "requester", t)
		if err != nil {
			return // a requester outside the directory has no address to write to
		}
		if _, err := s.sendEmail(ctx, tenantID, t.ID, email, subject, body); err != nil {
			slog.Warn("system email", "ticket", t.Key, "err", err)
		}
		_ = s.notify(ctx, tenantID, email, subject, t.Key+" · "+t.Title, link)
	}
	toPerson := func(name, subject, body string) {
		if strings.TrimSpace(name) == "" {
			return
		}
		told[strings.ToLower(strings.TrimSpace(name))] = true
		email, err := s.resolveEmail(ctx, tenantID, name, t)
		if err != nil {
			slog.Info("system notification skipped", "ticket", t.Key, "to", name, "err", err)
			return
		}
		if err := s.notify(ctx, tenantID, email, subject, t.Key+" · "+t.Title, link); err != nil {
			slog.Warn("system notification", "ticket", t.Key, "err", err)
		}
		if mutes.Agents {
			return
		}
		if _, err := s.sendEmail(ctx, tenantID, t.ID, email, subject, body); err != nil {
			slog.Warn("system email", "ticket", t.Key, "err", err)
		}
	}

	switch ev.Kind {
	case ticket.EventCreated:
		toRequester("Abbiamo ricevuto la tua richiesta "+t.Key,
			fmt.Sprintf("Buongiorno %s,\n\nabbiamo registrato la tua segnalazione %s \"%s\" con priorità P%d.\nTi scriviamo a ogni aggiornamento. Puoi seguirla e rispondere da qui:\n%s\n", t.Requester, t.Key, t.Title, t.Priority, url))
		if t.Assignee != "" && !same(t.Assignee, ev.Actor) {
			toPerson(t.Assignee, "Ti è stato assegnato "+t.Key,
				fmt.Sprintf("%s ti ha assegnato %s \"%s\" (P%d, aperto da %s).\n\n%s\n", ev.Actor, t.Key, t.Title, t.Priority, t.Requester, url))
		}

	case ticket.EventAssigned:
		if t.Assignee != "" && !same(t.Assignee, ev.Actor) {
			toPerson(t.Assignee, "Ti è stato assegnato "+t.Key,
				fmt.Sprintf("%s ti ha assegnato %s \"%s\" (P%d, aperto da %s).\n\n%s\n", ev.Actor, t.Key, t.Title, t.Priority, t.Requester, url))
		}

	case ticket.EventCommented:
		c := ev.Comment
		if c == nil {
			return
		}
		for _, m := range ev.Mentions {
			toPerson(m, ev.Actor+" ti ha menzionato su "+t.Key,
				fmt.Sprintf("%s ti ha menzionato su %s \"%s\":\n\n%s\n\n%s\n", ev.Actor, t.Key, t.Title, c.Body, url))
		}
		if c.Kind != "reply" {
			return
		}
		if ev.FromRequester {
			to := t.Assignee
			if to == "" || same(to, ev.Actor) {
				return
			}
			toPerson(to, "Nuova risposta del richiedente su "+t.Key,
				fmt.Sprintf("%s ha scritto su %s \"%s\":\n\n%s\n\n%s\n", ev.Actor, t.Key, t.Title, c.Body, url))
			return
		}
		toRequester("Aggiornamento su "+t.Key+": "+t.Title,
			fmt.Sprintf("Buongiorno %s,\n\n%s ha risposto alla tua richiesta %s:\n\n%s\n\nPuoi rispondere da qui:\n%s\n", t.Requester, c.Author, t.Key, c.Body, url))

	case ticket.EventStageChanged:
		if t.Status == "resolved" && !strings.EqualFold(ev.From, t.Stage) {
			toRequester("Risolto: "+t.Key+" "+t.Title,
				fmt.Sprintf("Buongiorno %s,\n\nla tua richiesta %s \"%s\" è stata risolta.\nSe il problema persiste rispondi dal ticket e lo riapriamo. Ci aiuti dicendoci com'è andata? Il questionario richiede un minuto:\n%s\n", t.Requester, t.Key, t.Title, url))
		}

	case ticket.EventSLAAtRisk:
		if t.Assignee != "" {
			if email, err := s.resolveEmail(ctx, tenantID, t.Assignee, t); err == nil {
				_ = s.notify(ctx, tenantID, email, "SLA a rischio: "+t.Key, t.Title, link)
			}
		}

	case ticket.EventSLABreached:
		subject := "SLA scaduto: " + t.Key
		body := fmt.Sprintf("Il ticket %s \"%s\" (P%d) ha superato l'obiettivo di risoluzione.\n\n%s\n", t.Key, t.Title, t.Priority, url)
		if t.Assignee != "" {
			toPerson(t.Assignee, subject, body)
			return
		}
		// Nobody has it: the administrators hear about it.
		list, err := s.adminEmails(ctx, tenantID)
		if err != nil {
			return
		}
		for _, e := range list {
			toPerson(e, subject, body)
		}
	}
}

// tellFollowers puts a notification in the bell of the people who follow
// the ticket and did not hear about the event already.
func (s *Service) tellFollowers(ctx context.Context, tenantID string, ev ticket.Event, told map[string]bool) {
	var title string
	t := ev.Ticket
	switch ev.Kind {
	case ticket.EventCommented:
		if ev.Comment == nil {
			return
		}
		title = ev.Actor + " ha scritto su " + t.Key
		if ev.Comment.Kind == "note" {
			title = ev.Actor + " ha lasciato una nota su " + t.Key
		}
	case ticket.EventStageChanged:
		stage := t.Stage
		if n := len(t.History); n > 0 && t.History[n-1].Label != "" {
			stage = t.History[n-1].Label
		}
		title = t.Key + " è passato a: " + stage
	case ticket.EventAssigned:
		title = t.Key + " è stato assegnato a " + firstNonEmpty(t.Assignee, "nessuno")
	case ticket.EventSLABreached:
		title = "SLA scaduto: " + t.Key
	default:
		return
	}
	if s.Tickets == nil {
		return
	}
	list, err := s.Tickets.Followers(ctx, tenantID, t.ID)
	if err != nil {
		slog.Warn("followers", "ticket", t.Key, "err", err)
		return
	}
	for _, f := range list {
		if told[strings.ToLower(f)] {
			continue
		}
		told[strings.ToLower(f)] = true
		email, err := s.resolveEmail(ctx, tenantID, f, t)
		if err != nil {
			continue
		}
		if err := s.notify(ctx, tenantID, email, title, t.Title, "#/ticket/"+t.ID); err != nil {
			slog.Warn("follower notification", "ticket", t.Key, "err", err)
		}
	}
}

func firstNonEmpty(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

func (s *Service) adminEmails(ctx context.Context, tenantID string) ([]string, error) {
	var out []string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT email FROM people WHERE role = 'admin' AND active ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	return out, err
}
