// Package inbound turns email into tickets: the worker reads the mailboxes
// set in the console (IMAP or Microsoft 365), a new message opens a ticket
// and a reply, recognised by the ticket code in the subject, is added to
// its ticket. Filters set the type, category, priority, assignee, company
// and tags of the new tickets, or ignore messages.
package inbound

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrNotFound is returned when a mailbox or filter does not exist.
var ErrNotFound = errors.New("not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Service stores mailboxes and filters and imports messages.
type Service struct {
	Pool    *pgxpool.Pool
	Tickets *ticket.Service
	Secrets *secret.Box
	// AllowPrivate lets mailboxes live on private addresses (on-prem).
	AllowPrivate bool
	// Own are the addresses the platform sends from: messages from them
	// are never imported.
	Own []string
	// Connect opens a mailbox (tests replace it).
	Connect func(ctx context.Context, mb Mailbox, secret string, allowPrivate bool) (Fetcher, error)
	Now     func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func looksLikeUUID(v string) bool { return len(v) == 36 && strings.Count(v, "-") == 4 }

func uniqueViolation(err error, msg string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ValidationError{msg}
	}
	return err
}

// Mailbox is a mailbox read by the worker. The password or client secret
// is write-only: it never comes back.
type Mailbox struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	TLS        bool   `json:"tls"`
	Username   string `json:"username"`
	Folder     string `json:"folder"`
	MSTenant   string `json:"msTenant"`
	MSClientID string `json:"msClientId"`
	TicketType string `json:"ticketType"`
	Category   string `json:"category"`
	AddSenders bool   `json:"addSenders"`
	Active     bool   `json:"active"`
	// Secret is the password (IMAP) or client secret (Microsoft 365), sent
	// only to change it.
	Secret      string     `json:"secret,omitempty"`
	HasSecret   bool       `json:"hasSecret"`
	LastCheckAt *time.Time `json:"lastCheckAt,omitempty"`
	LastError   string     `json:"lastError"`
	Imported    int        `json:"imported"`
}

func (m *Mailbox) normalize() error {
	m.Name = strings.TrimSpace(m.Name)
	m.Host = strings.ToLower(strings.TrimSpace(m.Host))
	m.Username = strings.TrimSpace(m.Username)
	m.Folder = strings.TrimSpace(m.Folder)
	m.MSTenant, m.MSClientID = strings.TrimSpace(m.MSTenant), strings.TrimSpace(m.MSClientID)
	m.Category = strings.TrimSpace(m.Category)
	if m.Name == "" || len([]rune(m.Name)) > 80 {
		return ValidationError{"il nome della casella è obbligatorio (massimo 80 caratteri)"}
	}
	if m.Folder == "" {
		m.Folder = "INBOX"
	}
	if m.TicketType == "" || m.TicketType == "service_request" {
		m.TicketType = map[bool]string{true: "request", false: "incident"}[m.TicketType == "service_request"]
	}
	if m.TicketType != "incident" && m.TicketType != "request" {
		return ValidationError{"i ticket da email sono incident o service request"}
	}
	switch m.Kind {
	case "imap":
		if m.Host == "" || strings.ContainsAny(m.Host, " /:@") {
			return ValidationError{"indica il server IMAP, es. imap.example.it"}
		}
		if m.Port == 0 {
			m.Port = 993
		}
		if m.Port < 1 || m.Port > 65535 {
			return ValidationError{"porta non valida"}
		}
		if m.Username == "" {
			return ValidationError{"indica l'utente della casella"}
		}
	case "microsoft":
		if m.MSTenant == "" || m.MSClientID == "" {
			return ValidationError{"indica l'ID del tenant e l'ID applicazione registrati in Microsoft Entra"}
		}
		if _, err := parseAddress(m.Username); err != nil {
			return ValidationError{"indica l'indirizzo della casella, es. assistenza@azienda.it"}
		}
		m.Host, m.Port, m.TLS = "", 443, true
	default:
		return ValidationError{"tipo di casella non valido: imap o microsoft"}
	}
	return nil
}

const mailboxCols = `id, name, kind, host, port, tls, username, folder, ms_tenant, ms_client_id, ticket_type, category,
	add_senders, active, secret_enc IS NOT NULL, last_check_at, last_error, imported`

func scanMailbox(r pgx.Row) (Mailbox, error) {
	var m Mailbox
	err := r.Scan(&m.ID, &m.Name, &m.Kind, &m.Host, &m.Port, &m.TLS, &m.Username, &m.Folder, &m.MSTenant, &m.MSClientID,
		&m.TicketType, &m.Category, &m.AddSenders, &m.Active, &m.HasSecret, &m.LastCheckAt, &m.LastError, &m.Imported)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// Mailboxes lists the mailboxes.
func (s *Service) Mailboxes(ctx context.Context, tenantID string) ([]Mailbox, error) {
	out := []Mailbox{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+mailboxCols+` FROM mailboxes ORDER BY lower(name)`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			m, err := scanMailbox(rows)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	return out, err
}

// SaveMailbox creates (empty ID) or updates a mailbox.
func (s *Service) SaveMailbox(ctx context.Context, tenantID, actor string, m Mailbox) (Mailbox, error) {
	if err := m.normalize(); err != nil {
		return Mailbox{}, err
	}
	var enc *string
	if m.Secret != "" {
		if s.Secrets == nil {
			return Mailbox{}, ValidationError{"imposta ITSM_ENCRYPTION_KEY sul server per salvare password e segreti"}
		}
		v, err := s.Secrets.Seal(m.Secret, tenantID)
		if err != nil {
			return Mailbox{}, err
		}
		enc = &v
	}
	m.Secret = ""
	var saved Mailbox
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if m.ID == "" {
			if enc == nil {
				return ValidationError{"indica la password (IMAP) o il segreto dell'applicazione (Microsoft 365)"}
			}
			saved, err = scanMailbox(tx.QueryRow(ctx, `INSERT INTO mailboxes (tenant_id, name, kind, host, port, tls, username, folder, ms_tenant, ms_client_id,
					ticket_type, category, add_senders, active, secret_enc)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15) RETURNING `+mailboxCols,
				tenantID, m.Name, m.Kind, m.Host, m.Port, m.TLS, m.Username, m.Folder, m.MSTenant, m.MSClientID, m.TicketType, m.Category, m.AddSenders, m.Active, enc))
		} else {
			if !looksLikeUUID(m.ID) {
				return ErrNotFound
			}
			saved, err = scanMailbox(tx.QueryRow(ctx, `UPDATE mailboxes SET name = $2, kind = $3, host = $4, port = $5, tls = $6, username = $7, folder = $8,
					ms_tenant = $9, ms_client_id = $10, ticket_type = $11, category = $12, add_senders = $13, active = $14,
					secret_enc = coalesce($15, secret_enc), last_error = CASE WHEN $15::text IS NULL THEN last_error ELSE '' END
				WHERE id = $1 RETURNING `+mailboxCols,
				m.ID, m.Name, m.Kind, m.Host, m.Port, m.TLS, m.Username, m.Folder, m.MSTenant, m.MSClientID, m.TicketType, m.Category, m.AddSenders, m.Active, enc))
		}
		if err != nil {
			return uniqueViolation(err, "esiste già una casella con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "mailbox.saved", "mailbox", saved.ID, map[string]any{"name": saved.Name, "kind": saved.Kind, "active": saved.Active, "secretChanged": enc != nil})
	})
	return saved, err
}

// DeleteMailbox removes a mailbox; the tickets it opened stay.
func (s *Service) DeleteMailbox(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM mailboxes WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "mailbox.deleted", "mailbox", id, map[string]string{"name": name})
	})
}

// Filter changes or ignores the messages that match.
type Filter struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Position        int      `json:"position"`
	Field           string   `json:"field"`
	Op              string   `json:"op"`
	Value           string   `json:"value"`
	Ignore          bool     `json:"ignore"`
	SetType         string   `json:"setType"`
	SetCategory     string   `json:"setCategory"`
	SetPriority     int      `json:"setPriority"`
	SetAssignee     string   `json:"setAssignee"`
	SetOrganization string   `json:"setOrganization"`
	AddTags         []string `json:"addTags"`
	Active          bool     `json:"active"`
}

var filterFields = map[string]bool{"from": true, "to": true, "subject": true, "body": true}
var filterOps = map[string]bool{"contains": true, "not_contains": true, "equals": true, "ends_with": true}

func (f *Filter) normalize() error {
	f.Name, f.Value = strings.TrimSpace(f.Name), strings.TrimSpace(f.Value)
	f.SetCategory, f.SetAssignee, f.SetOrganization = strings.TrimSpace(f.SetCategory), strings.TrimSpace(f.SetAssignee), strings.TrimSpace(f.SetOrganization)
	if f.Name == "" || len([]rune(f.Name)) > 80 {
		return ValidationError{"il nome del filtro è obbligatorio (massimo 80 caratteri)"}
	}
	if !filterFields[f.Field] || !filterOps[f.Op] {
		return ValidationError{"scegli campo (mittente, destinatario, oggetto, testo) e confronto"}
	}
	if f.Value == "" || len([]rune(f.Value)) > 200 {
		return ValidationError{"indica il valore da cercare (massimo 200 caratteri)"}
	}
	if f.SetType == "service_request" {
		f.SetType = "request"
	}
	if f.SetType != "" && f.SetType != "incident" && f.SetType != "request" {
		return ValidationError{"tipo non valido"}
	}
	if f.SetPriority < 0 || f.SetPriority > 4 {
		return ValidationError{"la priorità va da 1 a 4"}
	}
	tags, err := ticket.NormalizeTags(f.AddTags)
	if err != nil {
		return ValidationError{err.Error()}
	}
	f.AddTags = tags
	if !f.Ignore && f.SetType == "" && f.SetCategory == "" && f.SetPriority == 0 && f.SetAssignee == "" && f.SetOrganization == "" && len(f.AddTags) == 0 {
		return ValidationError{"scegli cosa fa il filtro: ignora il messaggio o imposta almeno un campo"}
	}
	return nil
}

const filterCols = `id, name, position, field, op, value, ignore, set_type, set_category, set_priority, set_assignee, set_organization, add_tags, active`

func scanFilter(r pgx.CollectableRow) (Filter, error) {
	var f Filter
	var prio int16
	err := r.Scan(&f.ID, &f.Name, &f.Position, &f.Field, &f.Op, &f.Value, &f.Ignore, &f.SetType, &f.SetCategory, &prio, &f.SetAssignee, &f.SetOrganization, &f.AddTags, &f.Active)
	f.SetPriority = int(prio)
	return f, err
}

// Filters lists the filters in the order they apply.
func (s *Service) Filters(ctx context.Context, tenantID string) ([]Filter, error) {
	out := []Filter{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+filterCols+` FROM mail_filters ORDER BY position, lower(name)`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scanFilter)
		return err
	})
	return out, err
}

// SaveFilter creates (empty ID) or updates a filter.
func (s *Service) SaveFilter(ctx context.Context, tenantID, actor string, f Filter) (Filter, error) {
	if err := f.normalize(); err != nil {
		return Filter{}, err
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if f.ID == "" {
			err = tx.QueryRow(ctx, `INSERT INTO mail_filters (tenant_id, name, position, field, op, value, ignore, set_type, set_category, set_priority,
					set_assignee, set_organization, add_tags, active) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14) RETURNING id`,
				tenantID, f.Name, f.Position, f.Field, f.Op, f.Value, f.Ignore, f.SetType, f.SetCategory, f.SetPriority, f.SetAssignee, f.SetOrganization, f.AddTags, f.Active).Scan(&f.ID)
		} else {
			if !looksLikeUUID(f.ID) {
				return ErrNotFound
			}
			var tag pgconn.CommandTag
			tag, err = tx.Exec(ctx, `UPDATE mail_filters SET name = $2, position = $3, field = $4, op = $5, value = $6, ignore = $7, set_type = $8,
					set_category = $9, set_priority = $10, set_assignee = $11, set_organization = $12, add_tags = $13, active = $14 WHERE id = $1`,
				f.ID, f.Name, f.Position, f.Field, f.Op, f.Value, f.Ignore, f.SetType, f.SetCategory, f.SetPriority, f.SetAssignee, f.SetOrganization, f.AddTags, f.Active)
			if err == nil && tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già un filtro con questo nome")
		}
		return db.Audit(ctx, tx, tenantID, actor, "mail_filter.saved", "mail_filter", f.ID, map[string]any{"name": f.Name})
	})
	return f, err
}

// DeleteFilter removes a filter.
func (s *Service) DeleteFilter(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM mail_filters WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "mail_filter.deleted", "mail_filter", id, map[string]string{"name": name})
	})
}

// LogEntry is one message read.
type LogEntry struct {
	ID         string    `json:"id"`
	Mailbox    string    `json:"mailbox"`
	Sender     string    `json:"sender"`
	Subject    string    `json:"subject"`
	TicketID   string    `json:"ticketId,omitempty"`
	TicketKey  string    `json:"ticketKey,omitempty"`
	Outcome    string    `json:"outcome"`
	Note       string    `json:"note"`
	ReceivedAt time.Time `json:"receivedAt"`
}

// Log lists the latest messages read.
func (s *Service) Log(ctx context.Context, tenantID string, limit int) ([]LogEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []LogEntry{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT e.id, coalesce(m.name, ''), e.sender, e.subject, coalesce(e.ticket_id::text, ''),
				coalesce(CASE t.type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END || t.number, ''),
				e.outcome, e.note, e.received_at
			FROM inbound_emails e LEFT JOIN mailboxes m ON m.id = e.mailbox_id LEFT JOIN tickets t ON t.id = e.ticket_id
			ORDER BY e.received_at DESC LIMIT $1`, limit)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (LogEntry, error) {
			var e LogEntry
			return e, r.Scan(&e.ID, &e.Mailbox, &e.Sender, &e.Subject, &e.TicketID, &e.TicketKey, &e.Outcome, &e.Note, &e.ReceivedAt)
		})
		return err
	})
	return out, err
}

// Poll reads every active mailbox of the tenant once.
func (s *Service) Poll(ctx context.Context, tenantID string) (int, error) {
	boxes, err := s.Mailboxes(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	total := 0
	for _, mb := range boxes {
		if !mb.Active {
			continue
		}
		n, err := s.Check(ctx, tenantID, mb.ID)
		total += n
		if err != nil && ctx.Err() == nil {
			slog.Warn("mailbox check failed", "tenant", tenantID, "mailbox", mb.Name, "err", err)
		}
	}
	return total, nil
}

// Check reads one mailbox now and imports its unread messages. The outcome
// (or the error) is saved on the mailbox for the console.
func (s *Service) Check(ctx context.Context, tenantID, id string) (int, error) {
	if !looksLikeUUID(id) {
		return 0, ErrNotFound
	}
	var mb Mailbox
	var enc *string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		mb, err = scanMailbox(tx.QueryRow(ctx, `SELECT `+mailboxCols+` FROM mailboxes WHERE id = $1`, id))
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT secret_enc FROM mailboxes WHERE id = $1`, id).Scan(&enc)
	})
	if err != nil {
		return 0, err
	}
	n, runErr := s.check(ctx, tenantID, mb, enc)
	msg := ""
	if runErr != nil {
		msg = runErr.Error()
		if len(msg) > 500 {
			msg = msg[:500]
		}
	}
	_ = db.InTenant(context.WithoutCancel(ctx), s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE mailboxes SET last_check_at = $2, last_error = $3, imported = imported + $4 WHERE id = $1`, id, s.now(), msg, n)
		return err
	})
	return n, runErr
}

func (s *Service) check(ctx context.Context, tenantID string, mb Mailbox, enc *string) (int, error) {
	if enc == nil {
		return 0, errors.New("manca la password o il segreto della casella")
	}
	if s.Secrets == nil {
		return 0, errors.New("ITSM_ENCRYPTION_KEY non impostata: impossibile leggere la password")
	}
	pass, err := s.Secrets.Open(*enc, tenantID)
	if err != nil {
		return 0, errors.New("la password salvata non si decifra più: inseriscila di nuovo")
	}
	connect := s.Connect
	if connect == nil {
		connect = Connect
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	f, err := connect(cctx, mb, pass, s.AllowPrivate)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	msgs, err := f.Fetch(cctx, 25)
	if err != nil {
		return 0, fmt.Errorf("lettura dei messaggi: %w", err)
	}
	n := 0
	for _, raw := range msgs {
		done, err := s.Import(cctx, tenantID, mb, raw.Data)
		if err != nil {
			slog.Warn("email import failed", "mailbox", mb.Name, "err", err)
		}
		// A message that cannot be imported is marked read anyway (and
		// logged), so one broken email does not block the mailbox.
		if err := f.MarkRead(cctx, raw.Ref); err != nil {
			return n, fmt.Errorf("segna come letto: %w", err)
		}
		if done {
			n++
		}
	}
	return n, nil
}
