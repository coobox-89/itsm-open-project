package ticket

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// SavedView is a named filter, search and order on the ticket list that
// belongs to one person.
type SavedView struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	View string `json:"view"`
	Type string `json:"type"`
	Q    string `json:"q"`
	Sort string `json:"sort"`
	// Shared shows the view to the whole service desk.
	Shared bool `json:"shared"`
	// Mine marks the views of the person asking: only those can be deleted.
	Mine      bool      `json:"mine"`
	CreatedAt time.Time `json:"createdAt"`
}

// ListViews returns the saved views of one person and the ones shared
// with the desk, in name order.
// Requesters (staff false) see only their own.
func (s *Service) ListViews(ctx context.Context, tenantID, userID string, staff bool) ([]SavedView, error) {
	out := []SavedView{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, view, type, q, sort, shared, user_id = $1, created_at FROM saved_views
			WHERE user_id = $1 OR (shared AND $2) ORDER BY lower(name), user_id = $1 DESC`, userID, staff)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v SavedView
			if err := rows.Scan(&v.ID, &v.Name, &v.View, &v.Type, &v.Q, &v.Sort, &v.Shared, &v.Mine, &v.CreatedAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

// SaveView stores a new view for one person. A name already in use is
// rejected, so a view is never overwritten by mistake.
func (s *Service) SaveView(ctx context.Context, tenantID, userID string, v SavedView) (SavedView, error) {
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || len([]rune(v.Name)) > 60 {
		return SavedView{}, ValidationError{"il nome della vista è obbligatorio (massimo 60 caratteri)"}
	}
	q := Query{View: v.View, Type: v.Type, Q: v.Q, Sort: v.Sort}
	if err := q.Normalize(); err != nil {
		return SavedView{}, err
	}
	v.View, v.Type, v.Q, v.Sort = q.View, q.Type, q.Q, q.Sort
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM saved_views WHERE user_id = $1`, userID).Scan(&n); err != nil {
			return err
		}
		if n >= 30 {
			return ValidationError{"hai già 30 viste salvate: eliminane una prima di aggiungerne altre"}
		}
		err := tx.QueryRow(ctx, `INSERT INTO saved_views (tenant_id, user_id, name, view, type, q, sort, shared) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id, created_at`, tenantID, userID, v.Name, v.View, v.Type, v.Q, v.Sort, v.Shared).Scan(&v.ID, &v.CreatedAt)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return ValidationError{"esiste già una vista con questo nome"}
		}
		return err
	})
	if err != nil {
		return SavedView{}, err
	}
	v.Mine = true
	return v, nil
}

// DeleteView removes one of the person's own views.
func (s *Service) DeleteView(ctx context.Context, tenantID, userID, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM saved_views WHERE id = $1 AND user_id = $2`, id, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}
