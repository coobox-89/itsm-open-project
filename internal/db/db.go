// Package db owns the PostgreSQL connection, migrations and the tenant
// transaction that makes Row-Level Security effective.
package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Open connects to PostgreSQL.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return pool, nil
}

// Migrate applies all pending migrations.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	goose.SetBaseFS(migrations)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	goose.SetLogger(goose.NopLogger())
	// Serialise migrations across processes: several replicas (or test
	// packages) starting together must not apply the same migration twice.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock(727001)"); err != nil {
		return err
	}
	defer func() { _, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock(727001)") }()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	// Migrations of work done in parallel may be merged in any order: one
	// numbered below the latest applied still runs.
	return goose.UpContext(ctx, sqlDB, "migrations", goose.WithAllowMissing())
}

// InTenant runs fn in a transaction scoped to one tenant: the role is
// switched to itsm_app and app.tenant_id is set, so every query is filtered
// by Row-Level Security even if the code forgets a WHERE clause.
func InTenant(ctx context.Context, pool *pgxpool.Pool, tenantID string, fn func(pgx.Tx) error) error {
	if tenantID == "" {
		return errors.New("tenant is required")
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE itsm_app"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID); err != nil {
			return err
		}
		return fn(tx)
	})
}

// CreateTenant inserts a tenant. It runs outside RLS on purpose: creating a
// tenant is a platform operation, not a tenant operation.
func CreateTenant(ctx context.Context, pool *pgxpool.Pool, id, name string) error {
	_, err := pool.Exec(ctx, `INSERT INTO tenants (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, id, name)
	return err
}

// Audit appends a hash-chained event inside a tenant transaction.
func Audit(ctx context.Context, tx pgx.Tx, tenantID, actor, action, entity, entityID string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	// Serialise writers per tenant so the chain has no forks.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", tenantID); err != nil {
		return err
	}
	var prev string
	err = tx.QueryRow(ctx, `SELECT hash FROM audit_events ORDER BY id DESC LIMIT 1`).Scan(&prev)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	sum := sha256.Sum256([]byte(prev + "|" + actor + "|" + action + "|" + entity + "|" + entityID + "|" + string(payload)))
	_, err = tx.Exec(ctx, `INSERT INTO audit_events (tenant_id, actor, action, entity, entity_id, data, prev_hash, hash)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		tenantID, actor, action, entity, entityID, payload, prev, hex.EncodeToString(sum[:]))
	return err
}
