// Package worker runs background jobs: it reads the mailboxes that open
// tickets, watches the SLA of open tickets, closes the tickets whose
// process closes them after some days and tries again the emails that
// could not be delivered.
package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Worker periodically evaluates open tickets.
type Worker struct {
	Pool     *pgxpool.Pool
	Tickets  *ticket.Service
	Interval time.Duration
	// RetryEmails, when set, delivers again the emails that failed.
	RetryEmails func(ctx context.Context, tenantID string) (int, error)
	// ReadMail, when set, imports the messages of the tenant's mailboxes,
	// every MailEvery ticks (default 4: two minutes).
	ReadMail  func(ctx context.Context, tenantID string) (int, error)
	MailEvery int
	// RunIdle, when set, starts the workflows that wait for a ticket to
	// stay untouched (every other tick).
	RunIdle func(ctx context.Context, tenantID string) (int, error)
	// Retain, when set, deletes the records past the tenant's retention
	// (every 120 ticks: about an hour).
	Retain func(ctx context.Context, tenantID string) (int64, error)
	// Embed, when set, computes the embeddings of new or changed tickets
	// for similar-ticket search (every 4 ticks).
	Embed func(ctx context.Context, tenantID string) (int, error)
	ticks int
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
		w.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick runs every job once, for every tenant.
func (w *Worker) Tick(ctx context.Context) {
	rows, err := w.Pool.Query(ctx, `SELECT id FROM tenants`)
	if err != nil {
		slog.Error("worker: tenants", "err", err)
		return
	}
	tenants, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.Error("worker: tenants", "err", err)
		return
	}
	every := w.MailEvery
	if every <= 0 {
		every = 4
	}
	readMail := w.ReadMail != nil && w.ticks%every == 0
	idle := w.RunIdle != nil && w.ticks%2 == 0
	retain := w.Retain != nil && w.ticks%120 == 0
	embed := w.Embed != nil && w.ticks%4 == 1
	w.ticks++
	for _, tenantID := range tenants {
		if ctx.Err() != nil {
			return
		}
		if readMail {
			if n, err := w.ReadMail(ctx, tenantID); err != nil && ctx.Err() == nil {
				slog.Error("mailbox read failed", "tenant", tenantID, "err", err)
			} else if n > 0 {
				slog.Info("emails imported", "tenant", tenantID, "count", n)
			}
		}
		if idle {
			if n, err := w.RunIdle(ctx, tenantID); err != nil && ctx.Err() == nil {
				slog.Error("idle workflows failed", "tenant", tenantID, "err", err)
			} else if n > 0 {
				slog.Info("idle workflows started", "tenant", tenantID, "count", n)
			}
		}
		if embed {
			if n, err := w.Embed(ctx, tenantID); err != nil && ctx.Err() == nil {
				slog.Warn("ticket embeddings failed", "tenant", tenantID, "err", err)
			} else if n > 0 {
				slog.Info("ticket embeddings computed", "tenant", tenantID, "count", n)
			}
		}
		if retain {
			if n, err := w.Retain(ctx, tenantID); err != nil && ctx.Err() == nil {
				slog.Error("retention failed", "tenant", tenantID, "err", err)
			} else if n > 0 {
				slog.Info("records past retention deleted", "tenant", tenantID, "count", n)
			}
		}
		if err := w.scanSLA(ctx, tenantID); err != nil && ctx.Err() == nil {
			slog.Error("sla scan failed", "tenant", tenantID, "err", err)
		}
		if n, err := w.Tickets.AutoClose(ctx, tenantID); err != nil && ctx.Err() == nil {
			slog.Error("auto close failed", "tenant", tenantID, "err", err)
		} else if n > 0 {
			slog.Info("tickets closed automatically", "tenant", tenantID, "count", n)
		}
		if w.RetryEmails != nil {
			if n, err := w.RetryEmails(ctx, tenantID); err != nil && ctx.Err() == nil {
				slog.Error("email retry failed", "tenant", tenantID, "err", err)
			} else if n > 0 {
				slog.Info("emails retried", "tenant", tenantID, "count", n)
			}
		}
	}
}

// scanSLA raises, once per ticket, the breach and the at-risk warning of
// every open ticket of the tenant, page by page.
func (w *Worker) scanSLA(ctx context.Context, tenantID string) error {
	for _, view := range []string{"breached", "at_risk"} {
		kind := ticket.EventSLABreached
		if view == "at_risk" {
			kind = ticket.EventSLAAtRisk
		}
		for offset := 0; ; offset += 200 {
			page, err := w.Tickets.Search(ctx, tenantID, ticket.Query{View: view, Limit: 200, Offset: offset, Sort: "oldest"})
			if err != nil {
				return err
			}
			for _, t := range page.Items {
				raised, err := w.Tickets.RaiseSLA(ctx, tenantID, t, kind)
				if err != nil {
					return err
				}
				if raised {
					slog.Info("sla "+view, "tenant", tenantID, "ticket", t.Key)
				}
			}
			if offset+200 >= page.Total {
				break
			}
		}
	}
	return nil
}
