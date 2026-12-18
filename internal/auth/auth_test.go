package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
)

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected encoding %q", h)
	}
	if ok, _ := VerifyPassword(h, "correct horse battery"); !ok {
		t.Fatal("right password rejected")
	}
	if ok, _ := VerifyPassword(h, "wrong horse battery"); ok {
		t.Fatal("wrong password accepted")
	}
	if _, err := VerifyPassword("$bcrypt$x", "x"); err == nil {
		t.Fatal("foreign hash accepted")
	}
}

func TestTokenSignVerify(t *testing.T) {
	key := SessionKey(strings.Repeat("k", 32))
	now := time.Unix(1_800_000_000, 0)
	tok, err := sign(key, claims{Sub: "u", Tid: "t", Aud: audience, Iat: now.Unix(), Ims: now.UnixMilli(), Exp: now.Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if c, err := verify(key, tok, now); err != nil || c.Sub != "u" || c.Tid != "t" {
		t.Fatalf("verify: %v %+v", err, c)
	}
	if _, err := verify(key, tok, now.Add(2*time.Hour)); err == nil {
		t.Fatal("expired token accepted")
	}
	if _, err := verify(SessionKey(strings.Repeat("x", 32)), tok, now); err == nil {
		t.Fatal("token signed with another key accepted")
	}
	parts := strings.Split(tok, ".")
	forged, _ := sign([]byte("other"), claims{Sub: "admin", Tid: "t", Aud: audience, Exp: now.Add(time.Hour).Unix()})
	if _, err := verify(key, parts[0]+"."+strings.Split(forged, ".")[1]+"."+parts[2], now); err == nil {
		t.Fatal("tampered payload accepted")
	}
}

func setup(t *testing.T) *Service {
	t.Helper()
	url := os.Getenv("ITSM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("ITSM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	box, _ := secret.New(strings.Repeat("s", 40))
	return &Service{Pool: pool, Key: SessionKey(strings.Repeat("k", 40)), Box: box, AllowSignup: true, PublicURL: "https://alveo.test",
		Apps: map[string]App{"google": {"id", "secret"}, "microsoft": {"id", "secret"}}}
}

func uniqueEmail() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "p" + hex.EncodeToString(b) + "@example.org"
}

func TestRegisterLoginLogout(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	prepared := ""
	s.OnWorkspaceCreated = func(_ context.Context, tenantID, org, _, _ string) error { prepared = tenantID + "|" + org; return nil }
	email := uniqueEmail()
	if _, err := s.Register(ctx, RegisterInput{Name: "Paola", Email: email, Password: "short", Organization: "Acme"}); err == nil {
		t.Fatal("short password accepted")
	}
	reg, err := s.Register(ctx, RegisterInput{Name: "Paola Neri", Email: strings.ToUpper(email), Password: "una password lunga", Organization: "Acme Srl"})
	if err != nil {
		t.Fatal(err)
	}
	if reg.User.Role != RoleAdmin || reg.User.Email != email || prepared != reg.User.TenantID+"|Acme Srl" {
		t.Fatalf("register: %+v prepared=%q", reg.User, prepared)
	}
	if _, err := s.Register(ctx, RegisterInput{Name: "X", Email: email, Password: "una password lunga", Organization: "Altra"}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email: %v", err)
	}
	if _, err := s.Login(ctx, email, "password sbagliata"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password: %v", err)
	}
	if _, err := s.Login(ctx, uniqueEmail(), "qualunque"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown email: %v", err)
	}
	in, err := s.Login(ctx, " "+email+" ", "una password lunga")
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(ctx, in.AccessToken)
	if err != nil || p.Name != "Paola Neri" || p.Role != RoleAdmin || p.TenantID != reg.User.TenantID {
		t.Fatalf("authenticate: %v %+v", err, p)
	}
	if err := s.Logout(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, in.AccessToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("token still valid after logout: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	again, err := s.Login(ctx, email, "una password lunga")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, again.AccessToken); err != nil {
		t.Fatalf("new login after logout rejected: %v", err)
	}
	// Removing the membership closes access at once.
	if _, err := s.Pool.Exec(ctx, `DELETE FROM memberships WHERE user_id = $1`, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, again.AccessToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("token valid without membership: %v", err)
	}
}

func TestSignupClosed(t *testing.T) {
	s := setup(t)
	s.AllowSignup = false
	if _, err := s.Register(context.Background(), RegisterInput{Name: "A", Email: uniqueEmail(), Password: "una password lunga", Organization: "Acme"}); !errors.Is(err, ErrSignupClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestSocialIdentityLinking(t *testing.T) {
	s := setup(t)
	ctx := context.Background()

	// A new verified identity creates an account and a workspace.
	email := uniqueEmail()
	id1, err := s.resolve(ctx, "google", identity{Subject: "g-" + email, Email: email, Name: "Marco Blu", Verified: true})
	if err != nil {
		t.Fatal(err)
	}
	if again, err := s.resolve(ctx, "google", identity{Subject: "g-" + email, Email: "other@example.org"}); err != nil || again != id1 {
		t.Fatalf("returning identity: %v %s != %s", err, again, id1)
	}
	ws, _ := s.workspaces(ctx, id1)
	if len(ws) != 1 || ws[0].Role != RoleAdmin || ws[0].Name != "Spazio di Marco" {
		t.Fatalf("workspaces: %+v", ws)
	}

	// An unverified address never takes over an existing account.
	if _, err := s.resolve(ctx, "microsoft", identity{Subject: "m-" + email, Email: email, Name: "Intruso"}); err == nil {
		t.Fatal("unverified identity linked to an existing account")
	}

	// A verified address takes over a password account that was never
	// verified: the password (possibly set by someone else) is dropped.
	email2 := uniqueEmail()
	reg, err := s.Register(ctx, RegisterInput{Name: "Pre", Email: email2, Password: "password dell'intruso", Organization: "Trappola"})
	if err != nil {
		t.Fatal(err)
	}
	linked, err := s.resolve(ctx, "google", identity{Subject: "g-" + email2, Email: email2, Name: "Vero", Verified: true})
	if err != nil || linked != reg.User.ID {
		t.Fatalf("link: %v %s", err, linked)
	}
	if _, err := s.Login(ctx, email2, "password dell'intruso"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	if _, err := s.Authenticate(ctx, reg.AccessToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("old session still valid: %v", err)
	}
}

func TestOAuthStateIsBoundToBrowser(t *testing.T) {
	s := setup(t)
	if len(s.Providers()) != 2 {
		t.Fatalf("providers: %v", s.Providers())
	}
	target, nonce, err := s.Start("google")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(target, "code_challenge_method=S256") || !strings.Contains(target, "redirect_uri=https%3A%2F%2Falveo.test%2Fapi%2Fv1%2Fauth%2Foauth%2Fgoogle%2Fcallback") {
		t.Fatalf("auth url: %s", target)
	}
	state := target[strings.Index(target, "state=")+6:]
	if i := strings.Index(state, "&"); i >= 0 {
		state = state[:i]
	}
	ctx := context.Background()
	// Another browser (no or a different cookie) cannot complete the flow.
	for _, n := range []string{"", "other"} {
		if _, err := s.Callback(ctx, "google", "code", unescape(t, state), n); err == nil {
			t.Fatalf("callback accepted with nonce %q", n)
		}
	}
	// State minted for one provider is not valid for another.
	if _, err := s.Callback(ctx, "microsoft", "code", unescape(t, state), nonce); err == nil {
		t.Fatal("state accepted by another provider")
	}
	if _, _, err := s.Start("github"); err == nil {
		t.Fatal("unconfigured provider started")
	}
}

func TestDemoAccounts(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	s.DemoTenantID = "00000000-0000-4000-8000-0000000000d1"
	if err := db.CreateTenant(ctx, s.Pool, s.DemoTenantID, "Demo"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ { // idempotent
		if err := s.EnsureDemoAccounts(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{RoleAdmin, RoleAgent, RoleRequester} {
		sess, err := s.DemoLogin(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Authenticate(ctx, sess.AccessToken)
		if err != nil || p.Role != role || !p.Demo {
			t.Fatalf("%s: %v %+v", role, err, p)
		}
	}
	if _, err := s.Login(ctx, DemoAccounts[0].Email, ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal("demo account accepts an empty password")
	}
}

func unescape(t *testing.T, s string) string {
	t.Helper()
	v, err := url.QueryUnescape(s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTwoFactorAndAPITokens(t *testing.T) {
	s := setup(t)
	ctx := context.Background()
	email := uniqueEmail()
	reg, err := s.Register(ctx, RegisterInput{Name: "Sara Blu", Email: email, Password: "una password lunga", Organization: "Due passi"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.Authenticate(ctx, reg.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.Now = func() time.Time { return now }
	setup, err := s.SetupTwoFactor(ctx, p)
	if err != nil || !strings.HasPrefix(setup.URI, "otpauth://totp/") || !strings.HasPrefix(setup.QR, "data:image/png;base64,") {
		t.Fatalf("setup: %+v %v", setup, err)
	}
	if _, err := s.EnableTwoFactor(ctx, p, "000000"); !errors.Is(err, ErrBadCode) && TOTP(setup.Secret, now) != "000000" {
		t.Fatalf("wrong code: %v", err)
	}
	codes, err := s.EnableTwoFactor(ctx, p, TOTP(setup.Secret, now))
	if err != nil || len(codes) != 8 {
		t.Fatalf("enable: %v %v", codes, err)
	}

	// The password alone is not enough any more.
	in, err := s.Login(ctx, email, "una password lunga")
	if err != nil || !in.MFARequired || in.AccessToken != "" || in.MFAToken == "" {
		t.Fatalf("login with 2fa: %+v %v", in, err)
	}
	if _, err := s.Authenticate(ctx, in.MFAToken); err == nil {
		t.Fatal("the challenge works as a session")
	}
	// The code used to enable is spent; the next one works once.
	now = now.Add(30 * time.Second)
	code := TOTP(setup.Secret, now)
	done, err := s.LoginTwoFactor(ctx, in.MFAToken, code)
	if err != nil || done.AccessToken == "" || !done.User.TwoFactor {
		t.Fatalf("second step: %+v %v", done, err)
	}
	if _, err := s.LoginTwoFactor(ctx, in.MFAToken, code); !errors.Is(err, ErrBadCode) {
		t.Fatalf("a code worked twice: %v", err)
	}
	// A recovery code works once.
	if _, err := s.LoginTwoFactor(ctx, in.MFAToken, strings.ToUpper(codes[0])); err != nil {
		t.Fatalf("recovery code: %v", err)
	}
	if _, err := s.LoginTwoFactor(ctx, in.MFAToken, codes[0]); !errors.Is(err, ErrBadCode) {
		t.Fatalf("recovery code reused: %v", err)
	}
	if n, _ := s.RecoveryCodesLeft(ctx, p.UserID); n != 7 {
		t.Fatalf("codes left = %d", n)
	}
	// The challenge expires.
	now = now.Add(10 * time.Minute)
	if _, err := s.LoginTwoFactor(ctx, in.MFAToken, TOTP(setup.Secret, now)); err == nil {
		t.Fatal("an expired challenge was accepted")
	}
	// The administrator turns it off for a lost phone.
	if was, err := s.ResetTwoFactor(ctx, p.TenantID, email); err != nil || !was {
		t.Fatalf("reset: %v %v", was, err)
	}
	time.Sleep(5 * time.Millisecond)
	s.Now = nil
	if in, err := s.Login(ctx, email, "una password lunga"); err != nil || in.AccessToken == "" {
		t.Fatalf("login after reset: %+v %v", in, err)
	}

	// API tokens act in the workspace with their role until revoked.
	if _, err := s.CreateAPIToken(ctx, p.TenantID, "Sara Blu", APITokenInput{Name: "RMM", Role: "requester"}); err == nil {
		t.Fatal("a requester token was made")
	}
	tok, err := s.CreateAPIToken(ctx, p.TenantID, "Sara Blu", APITokenInput{Name: "RMM", Role: RoleAgent, Days: 30})
	if err != nil || !strings.HasPrefix(tok.Token, "alv_") {
		t.Fatalf("token: %+v %v", tok, err)
	}
	tp, err := s.Authenticate(ctx, tok.Token)
	if err != nil || tp.Role != RoleAgent || tp.TenantID != p.TenantID || !tp.Token || tp.Name != "API · RMM" {
		t.Fatalf("token principal: %+v %v", tp, err)
	}
	list, _ := s.APITokens(ctx, p.TenantID)
	if len(list) != 1 || list[0].Token != "" || list[0].LastUsedAt == nil {
		t.Fatalf("tokens: %+v", list)
	}
	if err := s.RevokeAPIToken(ctx, p.TenantID, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, tok.Token); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("revoked token accepted: %v", err)
	}
}
