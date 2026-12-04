package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrDecided is returned when an approval was already answered.
var ErrDecided = errors.New("already decided")

// Approval is a request for a decision, with the ticket it is about.
type Approval struct {
	ID            string     `json:"id"`
	TicketID      string     `json:"ticketId"`
	TicketKey     string     `json:"ticketKey"`
	TicketTitle   string     `json:"ticketTitle"`
	Description   string     `json:"description"`
	Requester     string     `json:"requester"`
	Category      string     `json:"category"`
	Automation    string     `json:"automation"`
	ApproverName  string     `json:"approverName"`
	ApproverEmail string     `json:"approverEmail"`
	Message       string     `json:"message"`
	Status        string     `json:"status"`
	Comment       string     `json:"comment"`
	DecidedBy     string     `json:"decidedBy"`
	CreatedAt     time.Time  `json:"createdAt"`
	DecidedAt     *time.Time `json:"decidedAt,omitempty"`
}

// Decision is the approver's answer.
type Decision struct {
	Approve bool   `json:"approve"`
	Comment string `json:"comment"`
}

// Notification is an in-app message for one person.
type Notification struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      string     `json:"link"`
	ReadAt    *time.Time `json:"readAt,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
}

// OutboundEmail is a message the platform sent or keeps in its outbox.
type OutboundEmail struct {
	ID        string     `json:"id"`
	TicketID  *string    `json:"ticketId,omitempty"`
	Recipient string     `json:"recipient"`
	Subject   string     `json:"subject"`
	Body      string     `json:"body"`
	Status    string     `json:"status"`
	Error     string     `json:"error,omitempty"`
	CreatedAt time.Time  `json:"createdAt"`
	SentAt    *time.Time `json:"sentAt,omitempty"`
}

// askApproval records the request and writes to the approver by email and
// in the app. The email link carries a secret that answers without signing in.
func (s *Service) askApproval(ctx context.Context, rs *runState, n Node, t ticket.Ticket) error {
	d := func(k string) string { return strings.TrimSpace(n.Data[k]) }
	email := strings.ToLower(d("approverEmail"))
	if email == "" {
		return errors.New("manca l'email di chi approva")
	}
	secret, hash, err := newToken()
	if err != nil {
		return err
	}
	msg := render(n.Data["message"], t, rs.vars, s.PublicURL)
	var id string
	err = db.InTenant(ctx, s.Pool, rs.tenant, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO approvals (tenant_id, run_id, ticket_id, node, approver_name, approver_email, message, token_hash, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
			rs.tenant, rs.id, t.ID, n.ID, d("approverName"), email, msg, hash, s.now()).Scan(&id)
	})
	if err != nil {
		return err
	}
	link := strings.TrimRight(s.PublicURL, "/") + "/#/approvazione/" + rs.tenant + "." + secret
	greeting := "Buongiorno"
	if name := d("approverName"); name != "" {
		greeting += " " + name
	}
	body := fmt.Sprintf("%s,\n\nti chiediamo di approvare la richiesta %s \"%s\" aperta da %s.\n", greeting, t.Key, t.Title, t.Requester)
	if msg != "" {
		body += "\n" + msg + "\n"
	}
	if t.Description != "" {
		body += "\nDettagli della richiesta:\n" + t.Description + "\n"
	}
	body += "\nPer approvare o respingere apri questo link:\n" + link + "\n\nPuoi rispondere anche dalla campanella delle notifiche, se accedi ad Alveo con questo indirizzo.\n"
	if _, err := s.sendEmail(ctx, rs.tenant, t.ID, email, "Approvazione richiesta: "+t.Key+" "+t.Title, body); err != nil {
		return err
	}
	return s.notify(ctx, rs.tenant, email, "Approvazione richiesta: "+t.Key, t.Title, "#/approvazioni")
}

// followProcessApproval links an approval block of a workflow to the
// approval the ticket's process is waiting for, if any. It returns who was
// asked, or "" when there is nothing to follow.
func (s *Service) followProcessApproval(ctx context.Context, rs *runState, n Node, t ticket.Ticket) (string, error) {
	var id, name, email string
	err := db.InTenant(ctx, s.Pool, rs.tenant, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT p.id, p.approver_name, p.approver_email FROM approvals p JOIN automation_runs r ON r.id = p.run_id
			WHERE p.ticket_id = $1 AND p.status = 'pending' AND r.automation_id IS NULL AND p.follows IS NULL
			ORDER BY p.created_at DESC LIMIT 1`, t.ID).Scan(&id, &name, &email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, hash, err := newToken() // never sent: only the process approval has a link
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO approvals (tenant_id, run_id, ticket_id, node, approver_name, approver_email, message, token_hash, created_at, follows)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			rs.tenant, rs.id, t.ID, n.ID, name, email, render(n.Data["message"], t, rs.vars, s.PublicURL), hash, s.now(), id)
		return err
	})
	if err != nil || id == "" {
		return "", err
	}
	if name == "" {
		name = email
	}
	return name, nil
}

const approvalSelect = `SELECT p.id, p.ticket_id,
		CASE t.type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END || t.number,
		t.title, t.description, t.requester, t.category, coalesce(a.name, 'Processo ' || CASE r.process
			WHEN 'request' THEN 'Service request' WHEN 'problem' THEN 'Problem' WHEN 'change' THEN 'Change' ELSE 'Incident' END),
		p.approver_name, p.approver_email, p.message, p.status, p.comment, p.decided_by, p.created_at, p.decided_at
	FROM approvals p JOIN tickets t ON t.id = p.ticket_id
	JOIN automation_runs r ON r.id = p.run_id LEFT JOIN automations a ON a.id = r.automation_id `

func scanApprovals(rows pgx.Rows) ([]Approval, error) {
	defer rows.Close()
	out := []Approval{}
	for rows.Next() {
		var a Approval
		if err := rows.Scan(&a.ID, &a.TicketID, &a.TicketKey, &a.TicketTitle, &a.Description, &a.Requester, &a.Category, &a.Automation,
			&a.ApproverName, &a.ApproverEmail, &a.Message, &a.Status, &a.Comment, &a.DecidedBy, &a.CreatedAt, &a.DecidedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// splitToken separates the tenant from the secret of an approval link.
func splitToken(token string) (tenant, secret string, ok bool) {
	tenant, secret, ok = strings.Cut(token, ".")
	if !ok || !looksLikeUUID(tenant) || len(secret) != 48 {
		return "", "", false
	}
	return tenant, secret, true
}

// ApprovalByToken returns the approval an email link points to.
func (s *Service) ApprovalByToken(ctx context.Context, token string) (Approval, error) {
	tenant, secret, ok := splitToken(token)
	if !ok {
		return Approval{}, ErrNotFound
	}
	var list []Approval
	err := db.InTenant(ctx, s.Pool, tenant, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, approvalSelect+`WHERE p.token_hash = $1 AND p.follows IS NULL`, hashSecret(secret))
		if err != nil {
			return err
		}
		list, err = scanApprovals(rows)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	if len(list) == 0 {
		return Approval{}, ErrNotFound
	}
	return list[0], nil
}

// DecideByToken answers an approval from its email link.
func (s *Service) DecideByToken(ctx context.Context, token string, dec Decision) (Approval, error) {
	tenant, secret, ok := splitToken(token)
	if !ok {
		return Approval{}, ErrNotFound
	}
	a, err := s.ApprovalByToken(ctx, token)
	if err != nil {
		return Approval{}, err
	}
	by := a.ApproverName
	if by == "" {
		by = a.ApproverEmail
	}
	return s.decide(ctx, tenant, `token_hash = $1`, hashSecret(secret), by, dec)
}

// Approvals lists the approvals addressed to an email, pending first.
func (s *Service) Approvals(ctx context.Context, tenantID, email string) ([]Approval, error) {
	var out []Approval
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, approvalSelect+`WHERE lower(p.approver_email) = lower($1) AND p.follows IS NULL
			ORDER BY p.status <> 'pending', p.created_at DESC LIMIT 100`, strings.TrimSpace(email))
		if err != nil {
			return err
		}
		out, err = scanApprovals(rows)
		return err
	})
	return out, err
}

// TicketApprovals lists the approvals asked for a ticket.
func (s *Service) TicketApprovals(ctx context.Context, tenantID, ticketID string) ([]Approval, error) {
	out := []Approval{}
	if !looksLikeUUID(ticketID) {
		return out, nil
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, approvalSelect+`WHERE p.ticket_id = $1 AND p.follows IS NULL ORDER BY p.created_at`, ticketID)
		if err != nil {
			return err
		}
		out, err = scanApprovals(rows)
		return err
	})
	return out, err
}

// DecideAsUser answers an approval from the app; only the person it was
// addressed to may answer.
func (s *Service) DecideAsUser(ctx context.Context, tenantID, id, email, name string, dec Decision) (Approval, error) {
	if !looksLikeUUID(id) {
		return Approval{}, ErrNotFound
	}
	var owner string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT approver_email FROM approvals WHERE id = $1 AND follows IS NULL`, id).Scan(&owner)
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !strings.EqualFold(owner, strings.TrimSpace(email))) {
		return Approval{}, ErrNotFound
	}
	if err != nil {
		return Approval{}, err
	}
	by := name
	if by == "" {
		by = email
	}
	return s.decide(ctx, tenantID, `id = $1`, id, by, dec)
}

// resumeMu keeps two answers to the same run from writing its log at once.
var resumeMu sync.Mutex

func (s *Service) decide(ctx context.Context, tenantID, where, arg, by string, dec Decision) (Approval, error) {
	status := "rejected"
	if dec.Approve {
		status = "approved"
	}
	comment := strings.TrimSpace(dec.Comment)
	if len([]rune(comment)) > 2000 {
		return Approval{}, ValidationError{"il commento è troppo lungo (massimo 2000 caratteri)"}
	}
	resumeMu.Lock()
	defer resumeMu.Unlock()
	var id, runID, node, ticketID string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE approvals SET status = $2, comment = $3, decided_by = $4, decided_at = $5
			WHERE `+where+` AND status = 'pending' AND follows IS NULL RETURNING id, run_id, node, ticket_id`, arg, status, comment, by, s.now()).
			Scan(&id, &runID, &node, &ticketID)
		if errors.Is(err, pgx.ErrNoRows) {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM approvals WHERE `+where, arg).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return ErrDecided
			}
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, by, "approval."+status, "ticket", ticketID, map[string]string{"approval": id, "comment": comment})
	})
	if err != nil {
		return Approval{}, err
	}
	if err := s.resume(ctx, tenantID, runID, node, status, comment, by); err != nil {
		return Approval{}, err
	}
	// Workflows that followed this approval get the same answer.
	var followers [][2]string
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE approvals SET status = $2, comment = $3, decided_by = $4, decided_at = $5
			WHERE follows = $1 AND status = 'pending' RETURNING run_id, node`, id, status, comment, by, s.now())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var f [2]string
			if err := rows.Scan(&f[0], &f[1]); err != nil {
				return err
			}
			followers = append(followers, f)
		}
		return rows.Err()
	})
	if err != nil {
		return Approval{}, err
	}
	for _, f := range followers {
		if err := s.resume(ctx, tenantID, f[0], f[1], status, comment, by); err != nil {
			slog.Warn("resume follower", "run", f[0], "err", err)
		}
	}
	var list []Approval
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, approvalSelect+`WHERE p.id = $1`, id)
		if err != nil {
			return err
		}
		list, err = scanApprovals(rows)
		return err
	})
	if err != nil || len(list) == 0 {
		return Approval{}, err
	}
	return list[0], nil
}

// resume continues a run from the approval node, on the branch of the answer.
func (s *Service) resume(ctx context.Context, tenantID, runID, node, status, comment, by string) error {
	var isProcess bool
	if err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT automation_id IS NULL FROM automation_runs WHERE id = $1`, runID).Scan(&isProcess)
	}); err != nil {
		return err
	}
	if isProcess {
		return s.resumeProcess(ctx, tenantID, runID, node, status, comment, by)
	}
	rs := &runState{id: runID, tenant: tenantID, vars: map[string]string{}}
	var raw, graph []byte
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT a.id, a.name, a.graph, r.ticket_id, r.log FROM automation_runs r
			JOIN automations a ON a.id = r.automation_id WHERE r.id = $1`, runID).
			Scan(&rs.auto.ID, &rs.auto.Name, &graph, &rs.ticketID, &raw)
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(graph, &rs.auto.Graph); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &rs.log); err != nil {
		return err
	}
	for _, e := range rs.log {
		rs.failed = rs.failed || !e.OK
	}
	word := map[string]string{"approved": "approvata", "rejected": "respinta"}[status]
	rs.vars["approval.decision"] = word
	rs.vars["approval.comment"] = comment
	rs.vars["approval.by"] = by

	n, ok := rs.auto.Graph.node(node)
	if !ok {
		// The workflow was edited and the node removed: record the answer
		// and end the run.
		rs.add(s, Node{ID: node, Type: ApprovalNode}, false, "il nodo di approvazione non esiste più nel workflow")
		return s.finish(ctx, rs, node)
	}
	note := fmt.Sprintf("Approvazione %s da %s.", word, by)
	if comment != "" {
		note += "\nCommento: " + comment
	}
	if _, err := s.Tickets.AddComment(ticket.Quiet(ctx), tenantID, s.actor(rs), rs.ticketID, ticket.CommentInput{Kind: "note", Body: note}); err != nil {
		rs.add(s, n, false, err.Error())
	} else {
		rs.add(s, n, true, fmt.Sprintf("%s da %s", word, by))
	}
	branch := "approved"
	if status != "approved" {
		branch = "rejected"
	}
	s.walk(ctx, rs, n.ID, branch)
	return s.finish(ctx, rs, node)
}

// finish saves a resumed run; it keeps waiting while other approvals of
// the same run are still pending.
func (s *Service) finish(ctx context.Context, rs *runState, node string) error {
	if !rs.waiting {
		var pending int
		err := db.InTenant(ctx, s.Pool, rs.tenant, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM approvals WHERE run_id = $1 AND status = 'pending'`, rs.id).Scan(&pending)
		})
		if err != nil {
			return err
		}
		rs.waiting = pending > 0
	}
	return s.saveRun(ctx, rs, node)
}

// Notifications lists a person's latest notifications and how many are unread.
func (s *Service) Notifications(ctx context.Context, tenantID, email string) ([]Notification, int, error) {
	out := []Notification{}
	var unread int
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		e := strings.ToLower(strings.TrimSpace(email))
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE lower(recipient) = $1 AND read_at IS NULL`, e).Scan(&unread); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT id, title, body, link, read_at, created_at FROM notifications
			WHERE lower(recipient) = $1 ORDER BY created_at DESC LIMIT 30`, e)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var n Notification
			if err := rows.Scan(&n.ID, &n.Title, &n.Body, &n.Link, &n.ReadAt, &n.CreatedAt); err != nil {
				return err
			}
			out = append(out, n)
		}
		return rows.Err()
	})
	return out, unread, err
}

// MarkRead marks one notification, or all of them when id is empty, as read.
func (s *Service) MarkRead(ctx context.Context, tenantID, email, id string) error {
	if id != "" && !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE notifications SET read_at = $3 WHERE lower(recipient) = lower($1)
			AND read_at IS NULL AND ($2 = '' OR id::text = $2)`, strings.TrimSpace(email), id, s.now())
		return err
	})
}

// Outbox lists the latest emails the platform sent or kept.
func (s *Service) Outbox(ctx context.Context, tenantID string, limit int) ([]OutboundEmail, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out := []OutboundEmail{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, ticket_id, recipient, subject, body, status, error, created_at, sent_at
			FROM outbound_emails ORDER BY created_at DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e OutboundEmail
			if err := rows.Scan(&e.ID, &e.TicketID, &e.Recipient, &e.Subject, &e.Body, &e.Status, &e.Error, &e.CreatedAt, &e.SentAt); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}
