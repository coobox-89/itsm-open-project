// Package worker runs background jobs. In this slice it watches SLA
// breaches; email intake, notifications and AI jobs join it later.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Worker periodically evaluates open tickets.
type Worker struct {
	Pool     *pgxpool.Pool
	Tickets  *ticket.Service
	Interval time.Duration
}

// Run blocks until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	if w.Interval == 0 {
		w.Interval = 30 * time.Second
	}
	t := time.NewTicker(w.Interval)
	defer t.Stop()
	slog.Info("worker started", "interval", w.Interval)
	for {
		if err := w.scanBreaches(ctx); err != nil && ctx.Err() == nil {
			slog.Error("sla scan failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// scanBreaches marks newly breached tickets once and writes an audit event.
// It lists tenants as the platform, then works inside each tenant scope.
func (w *Worker) scanBreaches(ctx context.Context) error {
	rows, err := w.Pool.Query(ctx, `SELECT id FROM tenants`)
	if err != nil {
		return err
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, tenantID := range tenants {
		list, err := w.Tickets.List(ctx, tenantID, 200)
		if err != nil {
			return err
		}
		for _, t := range list {
			if t.SLA.State != sla.StateBreached || t.ResolvedAt != nil {
				continue
			}
			err := db.InTenant(ctx, w.Pool, tenantID, func(tx pgx.Tx) error {
				tag, err := tx.Exec(ctx, `UPDATE tickets SET sla_breached_at = now() WHERE id = $1 AND sla_breached_at IS NULL`, t.ID)
				if err != nil || tag.RowsAffected() == 0 {
					return err
				}
				slog.Info("sla breached", "tenant", tenantID, "ticket", t.Key)
				return db.Audit(ctx, tx, tenantID, "system", "sla.breached", "ticket", t.ID, map[string]any{"key": t.Key, "priority": t.Priority})
			})
			if err != nil {
				return err
			}
		}
	}
	return nil
}
