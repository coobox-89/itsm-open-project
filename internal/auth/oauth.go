package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// App is an OAuth client registered with a provider.
type App struct {
	ClientID, ClientSecret string
}

type providerSpec struct {
	label, authURL, tokenURL, scope string
	pkce                            bool
}

var specs = map[string]providerSpec{
	"google": {
		label: "Google", authURL: "https://accounts.google.com/o/oauth2/v2/auth", tokenURL: "https://oauth2.googleapis.com/token",
		scope: "openid email profile", pkce: true,
	},
	"github": {
		label: "GitHub", authURL: "https://github.com/login/oauth/authorize", tokenURL: "https://github.com/login/oauth/access_token",
		scope: "read:user user:email",
	},
	"microsoft": {
		label: "Microsoft", authURL: "https://login.microsoftonline.com/common/oauth2/v2.0/authorize",
		tokenURL: "https://login.microsoftonline.com/common/oauth2/v2.0/token", scope: "openid email profile User.Read", pkce: true,
	},
}

// ProviderOrder is the order of the buttons on the sign-in page.
var ProviderOrder = []string{"google", "microsoft", "github"}

// Providers lists the social sign-in options that are fully configured.
func (s *Service) Providers() []string {
	out := []string{}
	if s.Box == nil || s.PublicURL == "" {
		return out
	}
	for _, p := range ProviderOrder {
		if a, ok := s.Apps[p]; ok && a.ClientID != "" && a.ClientSecret != "" {
			out = append(out, p)
		}
	}
	return out
}

func (s *Service) configured(provider string) (App, providerSpec, bool) {
	for _, p := range s.Providers() {
		if p == provider {
			return s.Apps[p], specs[p], true
		}
	}
	return App{}, providerSpec{}, false
}

func (s *Service) redirectURI(provider string) string {
	return strings.TrimRight(s.PublicURL, "/") + "/api/v1/auth/oauth/" + provider + "/callback"
}

type oauthState struct {
	Provider string `json:"p"`
	Verifier string `json:"v,omitempty"`
	Nonce    string `json:"n"`
	Expires  int64  `json:"e"`
}

const stateScope = "oauth-state"

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Start returns the provider URL and a nonce the caller stores in a cookie:
// the callback must present both, which binds it to the same browser.
func (s *Service) Start(provider string) (string, string, error) {
	app, spec, ok := s.configured(provider)
	if !ok {
		return "", "", ValidationError{"accesso con questo provider non configurato"}
	}
	st := oauthState{Provider: provider, Nonce: randomToken(24), Expires: s.now().Add(10 * time.Minute).Unix()}
	q := url.Values{
		"client_id":     {app.ClientID},
		"redirect_uri":  {s.redirectURI(provider)},
		"response_type": {"code"},
		"scope":         {spec.scope},
	}
	if spec.pkce {
		st.Verifier = randomToken(48)
		sum := sha256.Sum256([]byte(st.Verifier))
		q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
		q.Set("code_challenge_method", "S256")
	}
	if provider == "google" {
		q.Set("prompt", "select_account")
	}
	if provider == "microsoft" {
		q.Set("response_mode", "query")
	}
	raw, _ := json.Marshal(st)
	sealed, err := s.Box.Seal(string(raw), stateScope)
	if err != nil {
		return "", "", err
	}
	q.Set("state", sealed)
	return spec.authURL + "?" + q.Encode(), st.Nonce, nil
}

// identity is what a provider tells us about the person.
type identity struct {
	Subject, Email, Name string
	Verified             bool
}

// Callback completes a social sign-in.
func (s *Service) Callback(ctx context.Context, provider, code, state, nonce string) (Session, error) {
	app, spec, ok := s.configured(provider)
	if !ok {
		return Session{}, ValidationError{"accesso con questo provider non configurato"}
	}
	raw, err := s.Box.Open(state, stateScope)
	if err != nil {
		return Session{}, ValidationError{"richiesta di accesso non valida: riprova"}
	}
	var st oauthState
	if json.Unmarshal([]byte(raw), &st) != nil || st.Provider != provider || nonce == "" || st.Nonce != nonce {
		return Session{}, ValidationError{"richiesta di accesso non valida: riprova"}
	}
	if s.now().Unix() > st.Expires {
		return Session{}, ValidationError{"la richiesta di accesso è scaduta: riprova"}
	}
	if code == "" {
		return Session{}, ValidationError{"accesso annullato"}
	}
	form := url.Values{
		"client_id": {app.ClientID}, "client_secret": {app.ClientSecret}, "code": {code},
		"grant_type": {"authorization_code"}, "redirect_uri": {s.redirectURI(provider)},
	}
	if spec.pkce {
		form.Set("code_verifier", st.Verifier)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}
	if err := s.do(ctx, http.MethodPost, spec.tokenURL, "", strings.NewReader(form.Encode()), &tok); err != nil {
		return Session{}, err
	}
	if tok.AccessToken == "" {
		return Session{}, fmt.Errorf("%s token exchange failed: %s", provider, tok.Error)
	}
	id, err := s.fetchIdentity(ctx, provider, tok.AccessToken)
	if err != nil {
		return Session{}, err
	}
	userID, err := s.resolve(ctx, provider, id)
	if err != nil {
		return Session{}, err
	}
	if on, err := s.twoFactorOn(ctx, userID); err != nil {
		return Session{}, err
	} else if on {
		return s.challenge(userID)
	}
	return s.issue(ctx, userID, "")
}

func (s *Service) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (s *Service) do(ctx context.Context, method, endpoint, bearer string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "alveo")
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := s.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return fmt.Errorf("%s: HTTP %d", endpoint, res.StatusCode)
	}
	return json.Unmarshal(data, out)
}

func (s *Service) fetchIdentity(ctx context.Context, provider, token string) (identity, error) {
	switch provider {
	case "google":
		var u struct {
			Sub           string `json:"sub"`
			Email         string `json:"email"`
			EmailVerified bool   `json:"email_verified"`
			Name          string `json:"name"`
		}
		if err := s.do(ctx, http.MethodGet, "https://openidconnect.googleapis.com/v1/userinfo", token, nil, &u); err != nil {
			return identity{}, err
		}
		return identity{Subject: u.Sub, Email: u.Email, Name: u.Name, Verified: u.EmailVerified}, nil
	case "github":
		var u struct {
			ID    int64  `json:"id"`
			Login string `json:"login"`
			Name  string `json:"name"`
		}
		if err := s.do(ctx, http.MethodGet, "https://api.github.com/user", token, nil, &u); err != nil {
			return identity{}, err
		}
		var emails []struct {
			Email    string `json:"email"`
			Primary  bool   `json:"primary"`
			Verified bool   `json:"verified"`
		}
		if err := s.do(ctx, http.MethodGet, "https://api.github.com/user/emails", token, nil, &emails); err != nil {
			return identity{}, err
		}
		id := identity{Subject: fmt.Sprint(u.ID), Name: u.Name}
		if id.Name == "" {
			id.Name = u.Login
		}
		for _, e := range emails {
			if e.Primary && e.Verified {
				id.Email, id.Verified = e.Email, true
			}
		}
		return id, nil
	case "microsoft":
		var u struct {
			ID                string `json:"id"`
			DisplayName       string `json:"displayName"`
			Mail              string `json:"mail"`
			UserPrincipalName string `json:"userPrincipalName"`
		}
		if err := s.do(ctx, http.MethodGet, "https://graph.microsoft.com/v1.0/me", token, nil, &u); err != nil {
			return identity{}, err
		}
		email := u.Mail
		if email == "" {
			email = u.UserPrincipalName
		}
		// Graph does not say whether the address was verified: never link by it.
		return identity{Subject: u.ID, Email: email, Name: u.DisplayName}, nil
	}
	return identity{}, errors.New("unknown provider")
}

// resolve finds or creates the account behind a provider identity.
func (s *Service) resolve(ctx context.Context, provider string, id identity) (string, error) {
	if id.Subject == "" {
		return "", errors.New("provider returned no subject")
	}
	email := normEmail(id.Email)
	var userID, tenantID, org string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT user_id FROM user_identities WHERE provider = $1 AND subject = $2`, provider, id.Subject).Scan(&userID)
		if err == nil {
			_, err = tx.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
			return err
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if !emailRe.MatchString(email) {
			return ValidationError{"il provider non ha condiviso un indirizzo email: usa un altro metodo di accesso"}
		}
		var verified bool
		err = tx.QueryRow(ctx, `SELECT id, email_verified FROM users WHERE email = $1`, email).Scan(&userID, &verified)
		switch {
		case err == nil && !id.Verified:
			return ValidationError{"esiste già un account con questa email: entra con email e password"}
		case err == nil:
			// The provider proves the address. If our copy was never verified,
			// whoever set the password may not own it: drop the password and
			// any session issued with it.
			if !verified {
				if _, err := tx.Exec(ctx, `UPDATE users SET email_verified = true, password_hash = NULL, tokens_valid_after = now() WHERE id = $1`, userID); err != nil {
					return err
				}
			}
		case errors.Is(err, pgx.ErrNoRows):
			if !s.AllowSignup {
				return ErrSignupClosed
			}
			name := strings.TrimSpace(id.Name)
			if name == "" {
				name = strings.SplitN(email, "@", 2)[0]
			}
			if len([]rune(name)) > 120 {
				name = string([]rune(name)[:120])
			}
			if err := tx.QueryRow(ctx, `INSERT INTO users (email, name, email_verified) VALUES ($1, $2, $3) RETURNING id`,
				email, name, id.Verified).Scan(&userID); err != nil {
				return err
			}
			org = "Spazio di " + strings.Fields(name)[0]
			if tenantID, err = createWorkspace(ctx, tx, userID, org); err != nil {
				return err
			}
		default:
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_identities (provider, subject, user_id, email) VALUES ($1, $2, $3, $4)`,
			provider, id.Subject, userID, email); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE users SET last_login_at = now() WHERE id = $1`, userID)
		return err
	})
	if err != nil {
		return "", err
	}
	if tenantID != "" {
		if err := s.prepare(ctx, tenantID, org, userID); err != nil {
			return "", err
		}
	}
	return userID, nil
}
