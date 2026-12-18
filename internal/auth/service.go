// Package auth signs people in (email and password, or Google, GitHub and
// Microsoft), issues session tokens and resolves them to a tenant and a role.
// Accounts are platform-wide: one person can belong to several workspaces.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/secret"
)

// Roles, from the most to the least privileged.
const (
	RoleAdmin     = "admin"
	RoleAgent     = "agent"
	RoleRequester = "requester"
)

var (
	ErrInvalidCredentials = errors.New("email o password non corretti")
	ErrUnauthorized       = errors.New("sessione non valida o scaduta")
	ErrEmailTaken         = errors.New("esiste già un account con questa email")
	ErrSignupClosed       = errors.New("la registrazione di nuovi spazi di lavoro è chiusa")
	ErrNoWorkspace        = errors.New("il tuo account non appartiene ancora a nessuno spazio di lavoro")
)

// ValidationError is a problem with the input, shown to the person as is.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Service is the authentication service.
type Service struct {
	Pool *pgxpool.Pool
	// Key signs the session tokens. Derive it with SessionKey.
	Key []byte
	// Box encrypts the OAuth state; nil disables social sign-in.
	Box *secret.Box
	Now func() time.Time
	TTL time.Duration
	// PublicURL is the external address, used for OAuth redirects.
	PublicURL string
	Apps      map[string]App
	HTTP      *http.Client
	// AllowSignup lets anyone create a new workspace.
	AllowSignup bool
	// DemoTenantID enables the one-click demo accounts for that tenant.
	DemoTenantID string
	// OnWorkspaceCreated prepares a new tenant (settings, directory entry).
	OnWorkspaceCreated func(ctx context.Context, tenantID, organization, name, email string) error
}

// SessionKey derives the token-signing key from the operator secret.
func SessionKey(secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("alveo-session-v1"))
	return mac.Sum(nil)
}

// Principal is the person behind a request, inside one tenant.
type Principal struct {
	UserID   string
	TenantID string
	Role     string
	Name     string
	Email    string
	Demo     bool
	// Token marks a request made with an API token: it has no account.
	Token bool
}

// Can reports whether the principal holds at least the given role.
func (p Principal) Can(role string) bool { return rank(p.Role) >= rank(role) }

func rank(role string) int {
	switch role {
	case RoleAdmin:
		return 3
	case RoleAgent:
		return 2
	case RoleRequester:
		return 1
	}
	return 0
}

// Workspace is one tenant the person belongs to.
type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// Me describes the signed-in person.
type Me struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Email         string      `json:"email"`
	EmailVerified bool        `json:"emailVerified"`
	Role          string      `json:"role"`
	TenantID      string      `json:"tenantId"`
	Organization  string      `json:"organization"`
	Workspaces    []Workspace `json:"workspaces"`
	Demo          bool        `json:"demo"`
	// TwoFactor tells whether the sign-in asks for an authenticator code.
	TwoFactor bool `json:"twoFactor"`
}

// Session is returned on every successful sign-in.
type Session struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
	User        Me     `json:"user"`
	// MFARequired asks for the code of the authenticator app: the sign-in
	// goes on with MFAToken and the code, and no access token is given yet.
	MFARequired bool   `json:"mfa_required,omitempty"`
	MFAToken    string `json:"mfa_token,omitempty"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) ttl() time.Duration {
	if s.TTL > 0 {
		return s.TTL
	}
	return 8 * time.Hour
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func normEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

func checkName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 120 {
		return "", ValidationError{"inserisci il tuo nome (massimo 120 caratteri)"}
	}
	return name, nil
}

func checkPassword(pw string) error {
	if utf8.RuneCountInString(pw) < 10 || len(pw) > 256 {
		return ValidationError{"la password deve avere almeno 10 caratteri"}
	}
	return nil
}

// RegisterInput creates an account and its first workspace.
type RegisterInput struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Organization string `json:"organization"`
}

// Register creates the account, a new workspace and makes the person its admin.
func (s *Service) Register(ctx context.Context, in RegisterInput) (Session, error) {
	if !s.AllowSignup {
		return Session{}, ErrSignupClosed
	}
	name, err := checkName(in.Name)
	if err != nil {
		return Session{}, err
	}
	email := normEmail(in.Email)
	if !emailRe.MatchString(email) || len(email) > 254 {
		return Session{}, ValidationError{"indirizzo email non valido"}
	}
	if err := checkPassword(in.Password); err != nil {
		return Session{}, err
	}
	org := strings.TrimSpace(in.Organization)
	if n := utf8.RuneCountInString(org); n < 2 || n > 80 {
		return Session{}, ValidationError{"inserisci il nome dell'organizzazione (da 2 a 80 caratteri)"}
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		return Session{}, err
	}
	var userID, tenantID string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO users (email, name, password_hash, last_login_at) VALUES ($1, $2, $3, now()) RETURNING id`,
			email, name, hash).Scan(&userID); err != nil {
			return err
		}
		var err error
		tenantID, err = createWorkspace(ctx, tx, userID, org)
		return err
	})
	if isUnique(err) {
		return Session{}, ErrEmailTaken
	}
	if err != nil {
		return Session{}, err
	}
	if err := s.prepare(ctx, tenantID, org, userID); err != nil {
		return Session{}, err
	}
	return s.issue(ctx, userID, "")
}

// createWorkspace creates a tenant with the user as admin.
func createWorkspace(ctx context.Context, tx pgx.Tx, userID, org string) (string, error) {
	var tenantID string
	if err := tx.QueryRow(ctx, `INSERT INTO tenants (name) VALUES ($1) RETURNING id`, org).Scan(&tenantID); err != nil {
		return "", err
	}
	_, err := tx.Exec(ctx, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'admin')`, tenantID, userID)
	return tenantID, err
}

// prepare runs OnWorkspaceCreated once the new tenant is committed.
func (s *Service) prepare(ctx context.Context, tenantID, org, userID string) error {
	if s.OnWorkspaceCreated == nil {
		return nil
	}
	var name, email string
	if err := s.Pool.QueryRow(ctx, `SELECT name, email FROM users WHERE id = $1`, userID).Scan(&name, &email); err != nil {
		return err
	}
	return s.OnWorkspaceCreated(ctx, tenantID, org, name, email)
}

// Login checks email and password.
func (s *Service) Login(ctx context.Context, email, password string) (Session, error) {
	email = normEmail(email)
	var userID string
	var hash *string
	err := s.Pool.QueryRow(ctx, `SELECT id, password_hash FROM users WHERE email = $1`, email).Scan(&userID, &hash)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && hash == nil) {
		_, _ = VerifyPassword(dummyHash, password)
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, err
	}
	ok, err := VerifyPassword(*hash, password)
	if err != nil || !ok {
		return Session{}, ErrInvalidCredentials
	}
	if on, err := s.twoFactorOn(ctx, userID); err != nil {
		return Session{}, err
	} else if on {
		return s.challenge(userID)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID); err != nil {
		return Session{}, err
	}
	return s.issue(ctx, userID, "")
}

// Switch issues a token for another workspace of the same person.
func (s *Service) Switch(ctx context.Context, p Principal, tenantID string) (Session, error) {
	return s.issue(ctx, p.UserID, tenantID)
}

// Logout revokes every token issued so far to the person.
func (s *Service) Logout(ctx context.Context, p Principal) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET tokens_valid_after = now() WHERE id = $1`, p.UserID)
	return err
}

// issue signs a token for the user in tenantID, or in their first workspace.
func (s *Service) issue(ctx context.Context, userID, tenantID string) (Session, error) {
	ws, err := s.workspaces(ctx, userID)
	if err != nil {
		return Session{}, err
	}
	if len(ws) == 0 {
		return Session{}, ErrNoWorkspace
	}
	cur := ws[0]
	if tenantID != "" {
		found := false
		for _, w := range ws {
			if w.ID == tenantID {
				cur, found = w, true
			}
		}
		if !found {
			return Session{}, ErrUnauthorized
		}
	}
	now := s.now()
	tok, err := sign(s.Key, claims{Sub: userID, Tid: cur.ID, Aud: audience, Iat: now.Unix(), Ims: now.UnixMilli(), Exp: now.Add(s.ttl()).Unix()})
	if err != nil {
		return Session{}, err
	}
	me, err := s.me(ctx, userID, cur, ws)
	if err != nil {
		return Session{}, err
	}
	return Session{AccessToken: tok, ExpiresIn: int(s.ttl().Seconds()), User: me}, nil
}

func (s *Service) workspaces(ctx context.Context, userID string) ([]Workspace, error) {
	rows, err := s.Pool.Query(ctx, `SELECT t.id, t.name, m.role FROM memberships m JOIN tenants t ON t.id = m.tenant_id
		WHERE m.user_id = $1 ORDER BY m.created_at, t.name`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Workspace, error) {
		var w Workspace
		err := r.Scan(&w.ID, &w.Name, &w.Role)
		return w, err
	})
}

func (s *Service) me(ctx context.Context, userID string, cur Workspace, ws []Workspace) (Me, error) {
	m := Me{ID: userID, Role: cur.Role, TenantID: cur.ID, Organization: cur.Name, Workspaces: ws, Demo: cur.ID == s.DemoTenantID && s.DemoTenantID != ""}
	err := s.Pool.QueryRow(ctx, `SELECT name, email, email_verified, totp_enabled_at IS NOT NULL FROM users WHERE id = $1`, userID).
		Scan(&m.Name, &m.Email, &m.EmailVerified, &m.TwoFactor)
	return m, err
}

// Me returns the profile of the principal.
func (s *Service) Me(ctx context.Context, p Principal) (Me, error) {
	ws, err := s.workspaces(ctx, p.UserID)
	if err != nil {
		return Me{}, err
	}
	for _, w := range ws {
		if w.ID == p.TenantID {
			return s.me(ctx, p.UserID, w, ws)
		}
	}
	return Me{}, ErrUnauthorized
}

// Authenticate resolves a bearer token. Membership and revocation are checked
// on every call, so removing someone or signing out takes effect at once.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	if strings.HasPrefix(token, apiTokenPrefix) {
		return s.authenticateToken(ctx, token)
	}
	c, err := verify(s.Key, token, s.now())
	if err != nil {
		return Principal{}, ErrUnauthorized
	}
	p := Principal{UserID: c.Sub, TenantID: c.Tid}
	var validAfter time.Time
	err = s.Pool.QueryRow(ctx, `SELECT u.name, u.email, m.role, u.tokens_valid_after FROM users u
		JOIN memberships m ON m.user_id = u.id AND m.tenant_id = $2 WHERE u.id = $1`, c.Sub, c.Tid).
		Scan(&p.Name, &p.Email, &p.Role, &validAfter)
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthorized
	}
	if err != nil {
		return Principal{}, err
	}
	if c.Ims <= validAfter.UnixMilli() {
		return Principal{}, ErrUnauthorized
	}
	p.Demo = s.DemoTenantID != "" && p.TenantID == s.DemoTenantID
	return p, nil
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
