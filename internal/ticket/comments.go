package ticket

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Comment is a reply to the requester or an internal note.
type Comment struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Kind      string    `json:"kind"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
	// Channel is "web" or "email".
	Channel     string       `json:"channel"`
	Attachments []Attachment `json:"attachments,omitempty"`
}

// CommentInput is the payload to add a comment.
type CommentInput struct {
	Kind string `json:"kind"`
	Body string `json:"body"`
	// FromRequester marks a message written by the requester: it never
	// moves the ticket along its workflow.
	FromRequester bool `json:"-"`
	// Attachments are files the author uploaded in the editor (pending)
	// and sends with this message.
	Attachments []string `json:"attachments,omitempty"`
	// Channel and Files are set by the server for messages from email.
	Channel string `json:"-"`
	Files   []File `json:"-"`
}

// AddComment stores a reply or a note. The first reply of the service desk
// takes charge of the ticket: it is the "presa in carico" of the triage.
func (s *Service) AddComment(ctx context.Context, tenantID, actor, id string, in CommentInput) (Ticket, error) {
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" && (len(in.Attachments) > 0 || len(in.Files) > 0) {
		in.Body = "(allegati)"
	}
	if in.Body == "" || len(in.Body) > 20000 {
		return Ticket{}, ValidationError{"il testo è obbligatorio (massimo 20.000 caratteri)"}
	}
	if in.Channel == "" {
		in.Channel = "web"
	}
	if len(in.Attachments) > 20 {
		return Ticket{}, ValidationError{"al massimo 20 allegati per messaggio"}
	}
	if in.Kind == "" {
		in.Kind = "reply"
	}
	if in.Kind != "reply" && in.Kind != "note" {
		return Ticket{}, ValidationError{"tipo non valido: reply o note"}
	}
	var acked bool
	var added Comment
	var mentions []string
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		acked = cur.Fields["acknowledgedBy"] != "" || cur.Status == "resolved" || cur.Status == "closed"
		if err := tx.QueryRow(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, author, kind, body, channel, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)
			RETURNING id, author, kind, body, channel, created_at`, tenantID, id, actor, in.Kind, in.Body, in.Channel, s.Now()).
			Scan(&added.ID, &added.Author, &added.Kind, &added.Body, &added.Channel, &added.CreatedAt); err != nil {
			return err
		}
		for _, aid := range in.Attachments {
			if !looksLikeUUID(aid) {
				return ValidationError{"allegato non valido"}
			}
			var a Attachment
			err := tx.QueryRow(ctx, `UPDATE attachments SET comment_id = $3, pending = false
				WHERE id = $1 AND ticket_id = $2 AND comment_id IS NULL AND (NOT pending OR uploaded_by = $4)
				RETURNING `+attachmentCols, aid, id, added.ID, actor).
				Scan(&a.ID, &a.Name, &a.ContentType, &a.Size, &a.Inline, &a.Pending, &a.UploadedBy, &a.CreatedAt, &a.CommentID)
			if errors.Is(err, pgx.ErrNoRows) {
				return ValidationError{"un allegato non esiste più: caricalo di nuovo"}
			}
			if err != nil {
				return err
			}
			added.Attachments = append(added.Attachments, a)
		}
		for _, f := range in.Files {
			a, err := insertFile(ctx, tx, tenantID, id, &added.ID, actor, false, f)
			if err != nil {
				return err
			}
			added.Attachments = append(added.Attachments, a)
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, id, s.Now()); err != nil {
			return err
		}
		// People named with @ follow the ticket from now on.
		if !in.FromRequester {
			if mentions, err = mentioned(ctx, tx, in.Body, actor); err != nil {
				return err
			}
			for _, m := range mentions {
				if _, err := tx.Exec(ctx, `INSERT INTO ticket_followers (tenant_id, ticket_id, person) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, tenantID, id, m); err != nil {
					return err
				}
			}
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.commented", "ticket", id, map[string]string{"kind": in.Kind})
	})
	if err != nil {
		return Ticket{}, err
	}
	if in.Kind == "reply" && !acked && !in.FromRequester {
		if _, err := s.Update(ctx, tenantID, actor, id, UpdateInput{Take: true}); err != nil {
			return Ticket{}, err
		}
	}
	t, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return Ticket{}, err
	}
	s.emit(ctx, tenantID, Event{Kind: EventCommented, Ticket: t, Actor: actor, Comment: &added, FromRequester: in.FromRequester, Mentions: mentions})
	return t, nil
}

func loadComments(ctx context.Context, tx pgx.Tx, t *Ticket) error {
	rows, err := tx.Query(ctx, `SELECT id, author, kind, body, channel, created_at FROM ticket_comments WHERE ticket_id = $1 ORDER BY created_at, id`, t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.Comments = []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.Author, &c.Kind, &c.Body, &c.Channel, &c.CreatedAt); err != nil {
			return err
		}
		t.Comments = append(t.Comments, c)
	}
	return rows.Err()
}
