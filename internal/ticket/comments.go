package ticket

import (
	"context"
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
}

// CommentInput is the payload to add a comment.
type CommentInput struct {
	Kind string `json:"kind"`
	Body string `json:"body"`
	// FromRequester marks a message written by the requester: it never
	// moves the ticket along its workflow.
	FromRequester bool `json:"-"`
}

// AddComment stores a reply or a note. The first reply of the service desk
// takes charge of the ticket: it is the "presa in carico" of the triage.
func (s *Service) AddComment(ctx context.Context, tenantID, actor, id string, in CommentInput) (Ticket, error) {
	in.Body = strings.TrimSpace(in.Body)
	if in.Body == "" || len(in.Body) > 20000 {
		return Ticket{}, ValidationError{"il testo è obbligatorio (massimo 20.000 caratteri)"}
	}
	if in.Kind == "" {
		in.Kind = "reply"
	}
	if in.Kind != "reply" && in.Kind != "note" {
		return Ticket{}, ValidationError{"tipo non valido: reply o note"}
	}
	var acked bool
	var added Comment
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		acked = cur.Fields["acknowledgedBy"] != "" || cur.Status == "resolved" || cur.Status == "closed"
		if err := tx.QueryRow(ctx, `INSERT INTO ticket_comments (tenant_id, ticket_id, author, kind, body, created_at) VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, author, kind, body, created_at`, tenantID, id, actor, in.Kind, in.Body, s.Now()).
			Scan(&added.ID, &added.Author, &added.Kind, &added.Body, &added.CreatedAt); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, id, s.Now()); err != nil {
			return err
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
	s.emit(ctx, tenantID, Event{Kind: EventCommented, Ticket: t, Actor: actor, Comment: &added, FromRequester: in.FromRequester})
	return t, nil
}

func loadComments(ctx context.Context, tx pgx.Tx, t *Ticket) error {
	rows, err := tx.Query(ctx, `SELECT id, author, kind, body, created_at FROM ticket_comments WHERE ticket_id = $1 ORDER BY created_at, id`, t.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.Comments = []Comment{}
	for rows.Next() {
		var c Comment
		if err := rows.Scan(&c.ID, &c.Author, &c.Kind, &c.Body, &c.CreatedAt); err != nil {
			return err
		}
		t.Comments = append(t.Comments, c)
	}
	return rows.Err()
}
