package ticket

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// The everyday tools of the desk: customer companies, tags, links between
// tickets, merging duplicates and files.

// NormalizeTags trims, folds spaces and drops duplicates (case aside),
// keeping the order the tags were given in.
func NormalizeTags(in []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.Join(strings.Fields(t), " ")
		if t == "" {
			continue
		}
		if len([]rune(t)) > 40 {
			return nil, ValidationError{"un tag può avere al massimo 40 caratteri"}
		}
		if strings.ContainsAny(t, ",;") {
			return nil, ValidationError{"un tag non può contenere virgole o punti e virgola"}
		}
		k := strings.ToLower(t)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, t)
	}
	if len(out) > 20 {
		return nil, ValidationError{"un ticket può avere al massimo 20 tag"}
	}
	return out, nil
}

// organizationOf finds the company of a requester: the one written on the
// person in the directory, otherwise the company whose domain matches the
// address.
func organizationOf(ctx context.Context, tx pgx.Tx, requester string) (string, error) {
	who := strings.ToLower(strings.TrimSpace(requester))
	if who == "" {
		return "", nil
	}
	var org string
	err := tx.QueryRow(ctx, `SELECT organization FROM people WHERE (lower(name) = $1 OR lower(email) = $1) AND organization <> ''
		ORDER BY active DESC LIMIT 1`, who).Scan(&org)
	if err == nil || !errors.Is(err, pgx.ErrNoRows) {
		return org, err
	}
	email := who
	if !strings.Contains(email, "@") {
		if err := tx.QueryRow(ctx, `SELECT lower(email) FROM people WHERE lower(name) = $1 ORDER BY active DESC LIMIT 1`, who).Scan(&email); errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		} else if err != nil {
			return "", err
		}
	}
	return OrganizationForEmail(ctx, tx, email)
}

// OrganizationForEmail returns the active company one of whose domains
// ends the address ("" when none does).
func OrganizationForEmail(ctx context.Context, tx pgx.Tx, email string) (string, error) {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return "", nil
	}
	domain := strings.ToLower(strings.TrimSpace(email[at+1:]))
	var org string
	err := tx.QueryRow(ctx, `SELECT name FROM organizations WHERE active AND $1 = ANY(domains) ORDER BY name LIMIT 1`, domain).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return org, err
}

// Link is a ticket linked to another one.
type Link struct {
	ID     string `json:"id"`
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
	// Kind is how the linked ticket relates to this one: "related",
	// "parent" (it is the parent of this one) or "child".
	Kind string `json:"kind"`
}

var keyRe = regexp.MustCompile(`(?i)^\s*(INC|REQ|PRB|CHG)-(\d{1,12})\s*$`)

// KeyPattern finds ticket codes in text such as an email subject.
var KeyPattern = regexp.MustCompile(`(?i)\b(INC|REQ|PRB|CHG)-(\d{1,12})\b`)

// byKey finds a ticket by its code (INC-12) or id.
func byKey(ctx context.Context, tx pgx.Tx, key string) (Ticket, error) {
	if looksLikeUUID(strings.TrimSpace(key)) {
		return getTx(ctx, tx, strings.TrimSpace(key))
	}
	m := keyRe.FindStringSubmatch(key)
	if m == nil {
		return Ticket{}, ValidationError{fmt.Sprintf("%q non è un codice di ticket (es. INC-12)", strings.TrimSpace(key))}
	}
	typ := ""
	for t, p := range typePrefix {
		if strings.EqualFold(p, m[1]) {
			typ = t
		}
	}
	n, _ := strconv.ParseInt(m[2], 10, 64)
	t, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM tickets WHERE type = $1 AND number = $2`, typ, n))
	if errors.Is(err, ErrNotFound) {
		return t, ValidationError{fmt.Sprintf("il ticket %s non esiste", strings.ToUpper(strings.TrimSpace(key)))}
	}
	return t, err
}

// ByKey returns the ticket with this code (INC-12).
func (s *Service) ByKey(ctx context.Context, tenantID, key string) (Ticket, error) {
	var id string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		t, err := byKey(ctx, tx, key)
		id = t.ID
		return err
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

// LinkInput links the ticket to another one, named by its code.
type LinkInput struct {
	Key string `json:"key"`
	// Kind is "related" (default), "parent" (the other ticket is the
	// parent of this one) or "child".
	Kind string `json:"kind"`
}

// AddLink links two tickets.
func (s *Service) AddLink(ctx context.Context, tenantID, actor, id string, in LinkInput) (Ticket, error) {
	if in.Kind == "" {
		in.Kind = "related"
	}
	if in.Kind != "related" && in.Kind != "parent" && in.Kind != "child" {
		return Ticket{}, ValidationError{"tipo di collegamento non valido: related, parent o child"}
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		other, err := byKey(ctx, tx, in.Key)
		if err != nil {
			return err
		}
		if other.ID == cur.ID {
			return ValidationError{"un ticket non può essere collegato a se stesso"}
		}
		a, b, kind := cur.ID, other.ID, "related"
		switch in.Kind {
		case "parent":
			a, b, kind = other.ID, cur.ID, "parent"
		case "child":
			kind = "parent"
		}
		// One link per pair: a new one replaces the old.
		if _, err := tx.Exec(ctx, `DELETE FROM ticket_links WHERE (a = $1 AND b = $2) OR (a = $2 AND b = $1)`, cur.ID, other.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_links (tenant_id, a, b, kind, created_by) VALUES ($1, $2, $3, $4, $5)`, tenantID, a, b, kind, actor); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.linked", "ticket", cur.ID, map[string]string{"with": other.Key, "kind": in.Kind})
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

// RemoveLink removes the link between two tickets.
func (s *Service) RemoveLink(ctx context.Context, tenantID, actor, id, other string) (Ticket, error) {
	if !looksLikeUUID(id) || !looksLikeUUID(other) {
		return Ticket{}, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM ticket_links WHERE (a = $1 AND b = $2) OR (a = $2 AND b = $1)`, id, other)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.unlinked", "ticket", id, map[string]string{"with": other})
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

func loadLinks(ctx context.Context, tx pgx.Tx, t *Ticket) error {
	rows, err := tx.Query(ctx, `SELECT o.id, CASE o.type WHEN 'request' THEN 'REQ-' WHEN 'problem' THEN 'PRB-' WHEN 'change' THEN 'CHG-' ELSE 'INC-' END || o.number,
			o.title, o.status, CASE WHEN l.kind = 'related' THEN 'related' WHEN l.a = $1 THEN 'child' ELSE 'parent' END
		FROM ticket_links l JOIN tickets o ON o.id = CASE WHEN l.a = $1 THEN l.b ELSE l.a END
		WHERE l.a = $1 OR l.b = $1 ORDER BY l.created_at`, t.ID)
	if err != nil {
		return err
	}
	t.Links, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Link, error) {
		var l Link
		return l, r.Scan(&l.ID, &l.Key, &l.Title, &l.Status, &l.Kind)
	})
	return err
}

// Merge folds a duplicate into the ticket kept: its messages, files and
// links move there, both tickets get a note and the duplicate is closed.
func (s *Service) Merge(ctx context.Context, tenantID, actor, id, intoKey string) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	var keep Ticket
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		dup, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if dup.MergedInto != "" {
			return ValidationError{"il ticket è già stato unito a " + dup.MergedInto}
		}
		into, err := byKey(ctx, tx, intoKey)
		if err != nil {
			return err
		}
		if into.ID == dup.ID {
			return ValidationError{"scegli un ticket diverso da questo"}
		}
		if into.MergedInto != "" {
			return ValidationError{into.Key + " è già stato unito a " + into.MergedInto + ": unisci a quello"}
		}
		now := s.Now()
		// The first message of the duplicate is its description.
		if strings.TrimSpace(dup.Description) != "" {
			if _, err := tx.Exec(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, author, kind, body, channel, created_at)
				VALUES ($1, $2, $3, 'reply', $4, $5, $6)`, tenantID, into.ID, nonEmpty(dup.Requester, actor),
				clip(fmt.Sprintf("[da %s] %s\n\n%s", dup.Key, dup.Title, dup.Description), 20000), dup.Channel, dup.CreatedAt); err != nil {
				return err
			}
		}
		for _, q := range []string{
			`UPDATE ticket_comments SET ticket_id = $2 WHERE ticket_id = $1`,
			`UPDATE attachments SET ticket_id = $2 WHERE ticket_id = $1`,
			`UPDATE time_entries SET ticket_id = $2 WHERE ticket_id = $1`,
			// Links of the duplicate move unless the ticket kept has them already.
			`UPDATE ticket_links l SET a = $2 WHERE a = $1 AND b <> $2
				AND NOT EXISTS (SELECT 1 FROM ticket_links x WHERE (x.a = $2 AND x.b = l.b) OR (x.b = $2 AND x.a = l.b))`,
			`UPDATE ticket_links l SET b = $2 WHERE b = $1 AND a <> $2
				AND NOT EXISTS (SELECT 1 FROM ticket_links x WHERE (x.a = $2 AND x.b = l.a) OR (x.b = $2 AND x.a = l.a))`,
			`DELETE FROM ticket_links WHERE (a = $1 OR b = $1) AND $2::uuid IS NOT NULL`,
		} {
			if _, err := tx.Exec(ctx, q, dup.ID, into.ID); err != nil {
				return err
			}
		}
		tags, err := NormalizeTags(append(append([]string{}, into.Tags...), dup.Tags...))
		if err != nil {
			tags = into.Tags
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET tags = $2, updated_at = $3 WHERE id = $1`, into.ID, tags, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, author, kind, body, created_at) VALUES ($1, $2, $3, 'note', $4, $5)`,
			tenantID, into.ID, actor, fmt.Sprintf("%s (%s) è stato unito a questo ticket: messaggi e file sono qui sopra.", dup.Key, dup.Title), now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, author, kind, body, created_at) VALUES ($1, $2, $3, 'note', $4, $5)`,
			tenantID, dup.ID, actor, fmt.Sprintf("Unito a %s: la conversazione continua lì.", into.Key), now.Add(time.Millisecond)); err != nil {
			return err
		}
		// The duplicate closes in the stage its workflow uses for closed tickets.
		wf := cfg.workflow(dup.Type)
		stage := wf.stageForStatus("closed")
		if _, err := tx.Exec(ctx, `UPDATE tickets SET merged_into = $2, status = 'closed', stage = $3, updated_at = $4,
				resolved_at = coalesce(resolved_at, $4) WHERE id = $1`, dup.ID, into.Key, stage, now); err != nil {
			return err
		}
		if dup.Status != "closed" {
			if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, stage, at) VALUES ($1, $2, 'closed', $3, $4)`,
				tenantID, dup.ID, stage, now); err != nil {
				return err
			}
		}
		keep = into
		return db.Audit(ctx, tx, tenantID, actor, "ticket.merged", "ticket", dup.ID, map[string]string{"from": dup.Key, "into": into.Key})
	})
	if err != nil {
		return Ticket{}, err
	}
	// The duplicate closes without telling its requester "resolved": the
	// conversation goes on in the ticket kept.
	return s.Get(ctx, tenantID, keep.ID)
}

func nonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	r := []rune(s[:n])
	return string(r[:len(r)-1])
}

// Attachment is a file of a ticket or of one of its messages.
type Attachment struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ContentType string    `json:"contentType"`
	Size        int       `json:"size"`
	Inline      bool      `json:"inline,omitempty"`
	Pending     bool      `json:"pending,omitempty"`
	UploadedBy  string    `json:"uploadedBy"`
	CreatedAt   time.Time `json:"createdAt"`
	CommentID   string    `json:"commentId,omitempty"`
}

// File is the content of a new attachment.
type File struct {
	Name        string
	ContentType string
	Data        []byte
	Inline      bool
}

// MaxAttachment is the size limit of one file.
const MaxAttachment = 15 << 20

func (f *File) normalize() error {
	f.Name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == '"' {
			return '_'
		}
		return r
	}, f.Name))
	if f.Name == "" {
		f.Name = "file"
	}
	if r := []rune(f.Name); len(r) > 200 {
		f.Name = string(r[:200])
	}
	if len(f.Data) > MaxAttachment {
		return ValidationError{fmt.Sprintf("%s supera i %d MB", f.Name, MaxAttachment>>20)}
	}
	ct := strings.ToLower(strings.TrimSpace(f.ContentType))
	if ct == "" || strings.ContainsAny(ct, "\r\n") || len(ct) > 120 {
		ct = "application/octet-stream"
	}
	f.ContentType = ct
	return nil
}

func insertFile(ctx context.Context, tx pgx.Tx, tenantID, ticketID string, commentID *string, by string, pending bool, f File) (Attachment, error) {
	if err := f.normalize(); err != nil {
		return Attachment{}, err
	}
	sum := sha256.Sum256(f.Data)
	a := Attachment{Name: f.Name, ContentType: f.ContentType, Size: len(f.Data), Inline: f.Inline, Pending: pending, UploadedBy: by}
	err := tx.QueryRow(ctx, `INSERT INTO attachments (tenant_id, ticket_id, comment_id, name, content_type, size, sha256, data, inline, pending, uploaded_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id, created_at`,
		tenantID, ticketID, commentID, f.Name, f.ContentType, len(f.Data), hex.EncodeToString(sum[:]), f.Data, f.Inline, pending, by).Scan(&a.ID, &a.CreatedAt)
	if commentID != nil {
		a.CommentID = *commentID
	}
	return a, err
}

// Upload stores a file on the ticket. A pending file waits in the editor
// for the message it will be sent with.
func (s *Service) Upload(ctx context.Context, tenantID, actor, ticketID string, pending bool, f File) (Attachment, error) {
	var a Attachment
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := getTx(ctx, tx, ticketID); err != nil {
			return err
		}
		var used int64
		if err := tx.QueryRow(ctx, `SELECT coalesce(sum(size), 0) FROM attachments WHERE ticket_id = $1`, ticketID).Scan(&used); err != nil {
			return err
		}
		if used+int64(len(f.Data)) > 200<<20 {
			return ValidationError{"il ticket ha già 200 MB di file"}
		}
		var err error
		if a, err = insertFile(ctx, tx, tenantID, ticketID, nil, actor, pending, f); err != nil {
			return err
		}
		if pending {
			return nil
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.file_added", "ticket", ticketID, map[string]any{"name": a.Name, "size": a.Size})
	})
	return a, err
}

// Download returns a file with its content and the kind of message it
// belongs to ("" for files of the ticket), so callers can hide the files
// of internal notes.
func (s *Service) Download(ctx context.Context, tenantID, id string) (Attachment, []byte, string, string, error) {
	var a Attachment
	var data []byte
	var ticketID, kind string
	if !looksLikeUUID(id) {
		return a, nil, "", "", ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var cid *string
		err := tx.QueryRow(ctx, `SELECT a.id, a.name, a.content_type, a.size, a.inline, a.pending, a.uploaded_by, a.created_at, a.comment_id::text,
				a.ticket_id, coalesce(c.kind, ''), a.data
			FROM attachments a LEFT JOIN ticket_comments c ON c.id = a.comment_id WHERE a.id = $1`, id).
			Scan(&a.ID, &a.Name, &a.ContentType, &a.Size, &a.Inline, &a.Pending, &a.UploadedBy, &a.CreatedAt, &cid, &ticketID, &kind, &data)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if cid != nil {
			a.CommentID = *cid
		}
		return err
	})
	return a, data, ticketID, kind, err
}

// DeleteAttachment removes a file that is not part of a sent message.
func (s *Service) DeleteAttachment(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name, ticketID string
		var pending bool
		err := tx.QueryRow(ctx, `DELETE FROM attachments WHERE id = $1 AND comment_id IS NULL RETURNING name, ticket_id, pending`, id).Scan(&name, &ticketID, &pending)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || pending {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.file_removed", "ticket", ticketID, map[string]string{"name": name})
	})
}

const attachmentCols = `id, name, content_type, size, inline, pending, uploaded_by, created_at, coalesce(comment_id::text, '')`

func scanAttachment(r pgx.CollectableRow) (Attachment, error) {
	var a Attachment
	return a, r.Scan(&a.ID, &a.Name, &a.ContentType, &a.Size, &a.Inline, &a.Pending, &a.UploadedBy, &a.CreatedAt, &a.CommentID)
}

// loadFull adds what only the detail page shows: messages, files and links.
func loadFull(ctx context.Context, tx pgx.Tx, t *Ticket) error {
	if err := loadComments(ctx, tx, t); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT `+attachmentCols+` FROM attachments WHERE ticket_id = $1 AND NOT pending ORDER BY created_at, id`, t.ID)
	if err != nil {
		return err
	}
	files, err := pgx.CollectRows(rows, scanAttachment)
	if err != nil {
		return err
	}
	t.Attachments = []Attachment{}
	byComment := map[string][]Attachment{}
	for _, a := range files {
		if a.CommentID == "" {
			t.Attachments = append(t.Attachments, a)
		} else {
			byComment[a.CommentID] = append(byComment[a.CommentID], a)
		}
	}
	for i := range t.Comments {
		t.Comments[i].Attachments = byComment[t.Comments[i].ID]
	}
	if err := tx.QueryRow(ctx, `SELECT coalesce(sum(minutes), 0) FROM time_entries WHERE ticket_id = $1`, t.ID).Scan(&t.TimeSpent); err != nil {
		return err
	}
	if t.Followers, err = followers(ctx, tx, t.ID); err != nil {
		return err
	}
	if t.Checklist, err = checklist(ctx, tx, t.ID); err != nil {
		return err
	}
	return loadLinks(ctx, tx, t)
}

// TagCount is a tag with the number of tickets using it.
type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// Tags lists the tags in use, the most used first.
func (s *Service) Tags(ctx context.Context, tenantID string) ([]TagCount, error) {
	out := []TagCount{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tag, count(*) FROM tickets, unnest(tags) AS tag GROUP BY tag ORDER BY count(*) DESC, lower(tag) LIMIT 500`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (TagCount, error) {
			var t TagCount
			return t, r.Scan(&t.Name, &t.Count)
		})
		return err
	})
	return out, err
}

// RenameTag renames a tag (or merges it into another) on every ticket; an
// empty name removes it.
func (s *Service) RenameTag(ctx context.Context, tenantID, actor, from, to string) (int, error) {
	from = strings.TrimSpace(from)
	if from == "" {
		return 0, ValidationError{"indica il tag da cambiare"}
	}
	var repl []string
	if strings.TrimSpace(to) != "" {
		var err error
		if repl, err = NormalizeTags([]string{to}); err != nil {
			return 0, err
		}
	}
	n := 0
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, tags FROM tickets WHERE $1 = ANY(tags)`, from)
		if err != nil {
			return err
		}
		type row struct {
			id   string
			tags []string
		}
		list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
			var x row
			return x, r.Scan(&x.id, &x.tags)
		})
		if err != nil {
			return err
		}
		for _, x := range list {
			next := []string{}
			for _, t := range x.tags {
				if t == from {
					next = append(next, repl...)
				} else {
					next = append(next, t)
				}
			}
			next, _ = NormalizeTags(next)
			if _, err := tx.Exec(ctx, `UPDATE tickets SET tags = $2 WHERE id = $1`, x.id, next); err != nil {
				return err
			}
			n++
		}
		return db.Audit(ctx, tx, tenantID, actor, "tag.renamed", "tag", from, map[string]any{"to": strings.Join(repl, ""), "tickets": n})
	})
	return n, err
}
