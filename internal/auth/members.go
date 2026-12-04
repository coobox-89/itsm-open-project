package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The directory of a workspace (people) decides who may sign in to it:
// adding an active person gives their address access with the person's
// role, a new role applies at the next request, and deactivating the person
// takes the access away.

// ErrLastAdmin is returned when a change would leave a workspace without an
// active administrator.
var ErrLastAdmin = ValidationError{"nello spazio di lavoro deve restare almeno un amministratore attivo"}

// Member describes the access of one person of the directory.
type Member struct {
	// Email is the address the person signs in with.
	Email string `json:"email"`
	// Access is "active" (signed in at least once or has a password),
	// "invited" (no way in yet: needs an invite) or "none" (deactivated).
	Access string `json:"access"`
	// LastLoginAt is the last sign-in, when there was one.
	LastLoginAt *time.Time `json:"lastLoginAt,omitempty"`
	// TwoFactor tells whether the sign-in asks for an authenticator code.
	TwoFactor bool `json:"twoFactor"`
}

// CheckMemberChange fails when moving the person at oldEmail to email, with
// the role and state given, would leave the workspace without an admin.
func (s *Service) CheckMemberChange(ctx context.Context, tenantID, oldEmail, email, role string, active bool) error {
	if active && role == RoleAdmin {
		return nil
	}
	var others int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1 AND m.role = 'admin' AND u.email <> $2 AND u.email <> $3`,
		tenantID, normEmail(oldEmail), normEmail(email)).Scan(&others)
	if err != nil {
		return err
	}
	var wasAdmin bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1 AND m.role = 'admin' AND u.email IN ($2, $3))`, tenantID, normEmail(oldEmail), normEmail(email)).Scan(&wasAdmin); err != nil {
		return err
	}
	if wasAdmin && others == 0 {
		return ErrLastAdmin
	}
	return nil
}

// SyncMember applies a saved person to the access of the workspace. A new
// address gets an account without a password, to be completed with an
// invite or with Google, Microsoft or GitHub.
func (s *Service) SyncMember(ctx context.Context, tenantID, oldEmail, email, name, role string, active bool) (Member, error) {
	email, oldEmail = normEmail(email), normEmail(oldEmail)
	m := Member{Email: email, Access: "none"}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if oldEmail != "" && oldEmail != email {
			if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = (SELECT id FROM users WHERE email = $2)`, tenantID, oldEmail); err != nil {
				return err
			}
		}
		if !active {
			_, err := tx.Exec(ctx, `DELETE FROM memberships WHERE tenant_id = $1 AND user_id = (SELECT id FROM users WHERE email = $2)`, tenantID, email)
			return err
		}
		if !emailRe.MatchString(email) {
			return ValidationError{"indirizzo email non valido"}
		}
		if len([]rune(name)) > 120 {
			name = string([]rune(name)[:120])
		}
		var userID string
		var hasPassword, hasIdentity bool
		err := tx.QueryRow(ctx, `INSERT INTO users (email, name) VALUES ($1, $2)
			ON CONFLICT (email) DO UPDATE SET email = EXCLUDED.email
			RETURNING id, password_hash IS NOT NULL, EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = users.id), last_login_at`,
			email, name).Scan(&userID, &hasPassword, &hasIdentity, &m.LastLoginAt)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)
			ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role`, tenantID, userID, role); err != nil {
			return err
		}
		m.Access = "invited"
		if hasPassword || hasIdentity || m.LastLoginAt != nil {
			m.Access = "active"
		}
		return nil
	})
	return m, err
}

// Members returns the access of the given addresses in the workspace.
func (s *Service) Members(ctx context.Context, tenantID string) (map[string]Member, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.email, u.password_hash IS NOT NULL OR u.last_login_at IS NOT NULL
			OR EXISTS (SELECT 1 FROM user_identities i WHERE i.user_id = u.id), u.last_login_at,
			u.totp_enabled_at IS NOT NULL
		FROM memberships m JOIN users u ON u.id = m.user_id WHERE m.tenant_id = $1`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]Member{}
	for rows.Next() {
		var m Member
		var active bool
		if err := rows.Scan(&m.Email, &active, &m.LastLoginAt, &m.TwoFactor); err != nil {
			return nil, err
		}
		m.Access = "invited"
		if active {
			m.Access = "active"
		}
		out[m.Email] = m
	}
	return out, rows.Err()
}

// Password links: an invite to a workspace (valid 7 days) or a password
// reset (valid 1 hour). Only the hash of the secret is stored.
const (
	PurposeInvite = "invite"
	PurposeReset  = "reset"
)

// ErrBadLink is returned for an unknown, used or expired link.
var ErrBadLink = ValidationError{"il link non è valido o è scaduto: chiedine uno nuovo"}

// PasswordLink creates a link to set the password of the account at email.
// It returns the secret to put in the link, or "" when there is no account.
func (s *Service) PasswordLink(ctx context.Context, email, purpose string) (secret, name string, err error) {
	ttl := time.Hour
	if purpose == PurposeInvite {
		ttl = 7 * 24 * time.Hour
	}
	var userID string
	err = s.Pool.QueryRow(ctx, `SELECT id, name FROM users WHERE email = $1`, normEmail(email)).Scan(&userID, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	secret = hex.EncodeToString(b)
	_, err = s.Pool.Exec(ctx, `INSERT INTO password_links (token_hash, user_id, purpose, expires_at) VALUES ($1, $2, $3, $4)`,
		linkHash(secret), userID, purpose, s.now().Add(ttl))
	return secret, name, err
}

func linkHash(secret string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(secret)))
	return hex.EncodeToString(sum[:])
}

// LinkInfo is what the page of a password link shows.
type LinkInfo struct {
	Email   string `json:"email"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
}

// PasswordLinkInfo checks a link before the person types the password.
func (s *Service) PasswordLinkInfo(ctx context.Context, secret string) (LinkInfo, error) {
	var li LinkInfo
	err := s.Pool.QueryRow(ctx, `SELECT u.email, u.name, l.purpose FROM password_links l JOIN users u ON u.id = l.user_id
		WHERE l.token_hash = $1 AND l.used_at IS NULL AND l.expires_at > $2`, linkHash(secret), s.now()).Scan(&li.Email, &li.Name, &li.Purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		return li, ErrBadLink
	}
	return li, err
}

// SetPassword uses a link: it sets the password, proves the address, ends
// every other session and signs the person in.
func (s *Service) SetPassword(ctx context.Context, secret, password string) (Session, error) {
	if err := checkPassword(password); err != nil {
		return Session{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return Session{}, err
	}
	var userID string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `UPDATE password_links SET used_at = $2 WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
			RETURNING user_id`, linkHash(secret), s.now()).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrBadLink
		}
		if err != nil {
			return err
		}
		// Older links of the same account stop working too.
		if _, err := tx.Exec(ctx, `UPDATE password_links SET used_at = $2 WHERE user_id = $1 AND used_at IS NULL`, userID, s.now()); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE users SET password_hash = $2, email_verified = true, tokens_valid_after = $3, last_login_at = $3 WHERE id = $1`,
			userID, hash, s.now().Add(-time.Second))
		return err
	})
	if err != nil {
		return Session{}, err
	}
	// A new password does not skip the second step.
	if on, err := s.twoFactorOn(ctx, userID); err != nil {
		return Session{}, err
	} else if on {
		return s.challenge(userID)
	}
	return s.issue(ctx, userID, "")
}
