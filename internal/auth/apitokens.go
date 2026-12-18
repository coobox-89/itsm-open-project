package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// API tokens let other systems (monitoring, RMM, scripts) call the API of
// one workspace with an agent or admin role. The token is shown once;
// only its hash is kept.

const apiTokenPrefix = "alv_"

// APIToken describes a token, never the token itself (but Token, once,
// when it is created).
type APIToken struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	Role       string     `json:"role"`
	CreatedBy  string     `json:"createdBy"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  *time.Time `json:"expiresAt,omitempty"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
	Token      string     `json:"token,omitempty"`
}

// APITokenInput creates a token; Days 0 means it never expires.
type APITokenInput struct {
	Name string `json:"name"`
	Role string `json:"role"`
	Days int    `json:"days"`
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

const tokenCols = `id, name, prefix, role, created_by, created_at, expires_at, last_used_at`

func scanToken(r pgx.CollectableRow) (APIToken, error) {
	var t APIToken
	err := r.Scan(&t.ID, &t.Name, &t.Prefix, &t.Role, &t.CreatedBy, &t.CreatedAt, &t.ExpiresAt, &t.LastUsedAt)
	return t, err
}

// APITokens lists the tokens of the workspace still in force.
func (s *Service) APITokens(ctx context.Context, tenantID string) ([]APIToken, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+tokenCols+` FROM api_tokens WHERE tenant_id = $1 AND revoked_at IS NULL ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanToken)
}

// CreateAPIToken makes a token for the workspace and returns it once.
func (s *Service) CreateAPIToken(ctx context.Context, tenantID, actor string, in APITokenInput) (APIToken, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		return APIToken{}, ValidationError{"dai un nome al token (per esempio il sistema che lo usa)"}
	}
	if in.Role != RoleAgent && in.Role != RoleAdmin {
		return APIToken{}, ValidationError{"il ruolo del token è agente o amministratore"}
	}
	if in.Days < 0 || in.Days > 730 {
		return APIToken{}, ValidationError{"la scadenza va da 1 a 730 giorni (0: nessuna)"}
	}
	var n int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE tenant_id = $1 AND revoked_at IS NULL`, tenantID).Scan(&n); err != nil {
		return APIToken{}, err
	}
	if n >= 50 {
		return APIToken{}, ValidationError{"ci sono già 50 token attivi: revocane qualcuno"}
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	plain := apiTokenPrefix + hex.EncodeToString(b)
	var expires *time.Time
	if in.Days > 0 {
		e := s.now().Add(time.Duration(in.Days) * 24 * time.Hour)
		expires = &e
	}
	rows, err := s.Pool.Query(ctx, `INSERT INTO api_tokens (tenant_id, name, prefix, token_hash, role, created_by, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+tokenCols, tenantID, in.Name, plain[:12], tokenHash(plain), in.Role, actor, expires)
	if err != nil {
		return APIToken{}, err
	}
	t, err := pgx.CollectExactlyOneRow(rows, scanToken)
	t.Token = plain
	return t, err
}

// RevokeAPIToken stops a token at once.
func (s *Service) RevokeAPIToken(ctx context.Context, tenantID, id string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE api_tokens SET revoked_at = now() WHERE tenant_id = $1 AND id::text = $2 AND revoked_at IS NULL`, tenantID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ValidationError{"token non trovato"}
	}
	return nil
}

// authenticateToken resolves an API token to a principal named after it.
func (s *Service) authenticateToken(ctx context.Context, token string) (Principal, error) {
	var p Principal
	var id string
	var used *time.Time
	err := s.Pool.QueryRow(ctx, `SELECT id, tenant_id, role, name, last_used_at FROM api_tokens
		WHERE token_hash = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > $2)`, tokenHash(token), s.now()).
		Scan(&id, &p.TenantID, &p.Role, &p.Name, &used)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, err
	}
	p.Name = "API · " + p.Name
	p.Token = true
	// The last use is written at most once a minute.
	if used == nil || s.now().Sub(*used) > time.Minute {
		if _, err := s.Pool.Exec(ctx, `UPDATE api_tokens SET last_used_at = $2 WHERE id = $1`, id, s.now()); err != nil {
			return Principal{}, err
		}
	}
	return p, nil
}
