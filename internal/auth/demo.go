package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DemoAccounts are the fictional people of the demo tenant, one per role.
var DemoAccounts = []struct{ Role, Name, Email string }{
	{RoleAdmin, "Giulia Ferri", "giulia.ferri@example.com"},
	{RoleAgent, "Luca Bassi", "luca.bassi@example.com"},
	{RoleRequester, "Anna Rossi", "anna.rossi@example.com"},
}

// EnsureDemoAccounts creates the demo accounts (without a password) and
// their memberships in the demo tenant. It is idempotent.
func (s *Service) EnsureDemoAccounts(ctx context.Context) error {
	if s.DemoTenantID == "" {
		return nil
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		for _, a := range DemoAccounts {
			var id string
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, $2)
				ON CONFLICT (email) DO UPDATE SET name = users.name RETURNING id`, a.Email, a.Name).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)
				ON CONFLICT (tenant_id, user_id) DO NOTHING`, s.DemoTenantID, id, a.Role); err != nil {
				return err
			}
		}
		return nil
	})
}

// DemoLogin signs in as the demo account with the given role.
func (s *Service) DemoLogin(ctx context.Context, role string) (Session, error) {
	if s.DemoTenantID == "" {
		return Session{}, ErrUnauthorized
	}
	for _, a := range DemoAccounts {
		if a.Role == role {
			var id string
			if err := s.Pool.QueryRow(ctx, `UPDATE users SET last_login_at = now() WHERE email = $1 RETURNING id`, a.Email).Scan(&id); err != nil {
				return Session{}, err
			}
			return s.issue(ctx, id, s.DemoTenantID)
		}
	}
	return Session{}, ValidationError{"ruolo demo non valido"}
}
