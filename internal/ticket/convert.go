package ticket

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// Convert turns a ticket into another type, for example an incident that
// turns out to be a service request: it keeps its number, history and
// fields and starts the process of the new type from its first stage.
func (s *Service) Convert(ctx context.Context, tenantID, actor, id, to string) (Ticket, error) {
	if _, ok := typePrefix[to]; !ok {
		return Ticket{}, ValidationError{"tipo non valido"}
	}
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	first := cfg.workflow(to).Initial()
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Type == to {
			return nil
		}
		now := s.Now()
		if _, err := tx.Exec(ctx, `UPDATE tickets SET type = $2, stage = $3, status = $4, resolved_at = NULL, updated_at = $5 WHERE id = $1`,
			id, to, first.Key, first.Status, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO ticket_status_events (tenant_id, ticket_id, status, stage, at) VALUES ($1, $2, $3, $4, $5)`,
			tenantID, id, first.Status, first.Key, now); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.converted", "ticket", id, map[string]string{
			"from": cur.Type, "to": to, "key": fmt.Sprintf("%s → %s", cur.Key, typePrefix[to]),
		})
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}

// AutoClose closes the tickets that stayed in a stage with automatic
// closure for its number of days, as in "closure three days after the
// resolution". It returns how many it closed.
func (s *Service) AutoClose(ctx context.Context, tenantID string) (int, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	closed := 0
	for _, typ := range Types {
		wf := cfg.workflow(typ)
		for _, st := range wf.Stages {
			if st.AutoCloseDays <= 0 {
				continue
			}
			var to string
			for _, k := range st.Next {
				if n, _ := wf.Stage(k); n.Status == "closed" {
					to = k
					break
				}
			}
			if to == "" {
				continue
			}
			before := s.Now().Add(-time.Duration(st.AutoCloseDays) * 24 * time.Hour)
			var ids []string
			err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, `SELECT t.id FROM tickets t WHERE t.type = $1 AND t.stage = $2 AND t.status = $3
					AND (SELECT max(e.at) FROM ticket_status_events e WHERE e.ticket_id = t.id) <= $4 LIMIT 200`, typ, st.Key, st.Status, before)
				if err != nil {
					return err
				}
				ids, err = pgx.CollectRows(rows, pgx.RowTo[string])
				return err
			})
			if err != nil {
				return closed, err
			}
			for _, id := range ids {
				target := to
				if _, err := s.Update(Quiet(ctx), tenantID, "Chiusura automatica", id, UpdateInput{Stage: &target}); err != nil {
					slog.Warn("auto close", "ticket", id, "err", err)
					continue
				}
				closed++
			}
		}
	}
	return closed, nil
}

// SetSystemField writes a field kept by the platform, such as the ticket
// that opened this one.
func (s *Service) SetSystemField(ctx context.Context, tenantID, id, key, value string) error {
	if d, ok := systemFields[key]; !ok || d.Kind != KindSystem {
		return ValidationError{"campo di sistema sconosciuto"}
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE tickets SET fields = fields || jsonb_build_object($2::text, $3::text) WHERE id = $1`, id, key, value)
		return err
	})
}
