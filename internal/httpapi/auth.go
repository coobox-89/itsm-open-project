package httpapi

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/auth"
)

// authn resolves the bearer token to a principal, or answers 401.
func (h *handlers) authn(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.o.Auth == nil {
			writeError(w, http.StatusUnauthorized, "autenticazione non configurata")
			return
		}
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			writeError(w, http.StatusUnauthorized, "accesso richiesto")
			return
		}
		p, err := h.o.Auth.Authenticate(r.Context(), strings.TrimSpace(tok))
		if err != nil {
			if !errors.Is(err, auth.ErrUnauthorized) {
				slog.Error("authenticate", "err", err)
			}
			writeError(w, http.StatusUnauthorized, auth.ErrUnauthorized.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
	})
}

// require lets through only principals holding at least role.
func require(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !principal(r).Can(role) {
				writeError(w, http.StatusForbidden, "il tuo ruolo non consente questa operazione")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// limiter is a small fixed-window rate limit per client address, for the
// sign-in endpoints (brute force and sign-up abuse).
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string]*bucket
}

type bucket struct {
	n     int
	reset time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string]*bucket{}}
}

func clientIP(r *http.Request) string {
	if f := r.Header.Get("X-Forwarded-For"); f != "" {
		return strings.TrimSpace(strings.Split(f, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (l *limiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now()
		key := clientIP(r)
		l.mu.Lock()
		if len(l.hits) > 10000 {
			for k, b := range l.hits {
				if now.After(b.reset) {
					delete(l.hits, k)
				}
			}
		}
		b := l.hits[key]
		if b == nil || now.After(b.reset) {
			b = &bucket{reset: now.Add(l.window)}
			l.hits[key] = b
		}
		b.n++
		over := b.n > l.max
		l.mu.Unlock()
		if over {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "troppi tentativi: riprova tra un minuto")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) authFail(w http.ResponseWriter, r *http.Request, err error) {
	var ve auth.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.Is(err, auth.ErrInvalidCredentials), errors.Is(err, auth.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, auth.ErrEmailTaken):
		writeError(w, http.StatusConflict, err.Error())
	case errors.Is(err, auth.ErrSignupClosed), errors.Is(err, auth.ErrNoWorkspace):
		writeError(w, http.StatusForbidden, err.Error())
	default:
		fail(w, r, err)
	}
}

func (h *handlers) authProviders(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"login": []string{}, "email": false, "signup": false, "demo": false, "demoAccounts": []any{}}
	if a := h.o.Auth; a != nil {
		out["login"], out["email"], out["signup"] = a.Providers(), true, a.AllowSignup
		if a.DemoTenantID != "" {
			out["demo"], out["demoAccounts"] = true, auth.DemoAccounts
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) withAuth(w http.ResponseWriter) bool {
	if h.o.Auth == nil {
		writeError(w, http.StatusServiceUnavailable, "autenticazione non configurata")
		return false
	}
	return true
}

func (h *handlers) register(w http.ResponseWriter, r *http.Request) {
	var in auth.RegisterInput
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.Register(r.Context(), in)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, s)
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) demoLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Role string `json:"role"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.DemoLogin(r.Context(), in.Role)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	m, err := h.o.Auth.Me(r.Context(), principal(r))
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if p.Demo {
		// Demo accounts are shared: signing out must not end everyone's session.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := h.o.Auth.Logout(r.Context(), p); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) switchWorkspace(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TenantID string `json:"tenantId"`
	}
	if !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.Switch(r.Context(), principal(r), in.TenantID)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

const oauthCookie = "alveo_oauth"

func (h *handlers) oauthStart(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	provider := chi.URLParam(r, "provider")
	target, nonce, err := h.o.Auth.Start(provider)
	if err != nil {
		h.oauthDone(w, r, "", err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: oauthCookie, Value: nonce, Path: "/api/v1/auth/oauth/" + provider, MaxAge: 600,
		HttpOnly: true, Secure: strings.HasPrefix(h.o.Auth.PublicURL, "https://"), SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *handlers) oauthCallback(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	provider := chi.URLParam(r, "provider")
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: "", Path: "/api/v1/auth/oauth/" + provider, MaxAge: -1})
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		h.oauthDone(w, r, "", auth.ValidationError{Msg: "accesso annullato"})
		return
	}
	nonce := ""
	if c, err := r.Cookie(oauthCookie); err == nil {
		nonce = c.Value
	}
	s, err := h.o.Auth.Callback(r.Context(), provider, q.Get("code"), q.Get("state"), nonce)
	if err != nil {
		h.oauthDone(w, r, "", err)
		return
	}
	if s.MFARequired {
		// The code of the authenticator app is asked on the sign-in page.
		h.oauthDone(w, r, "&mfa="+url.QueryEscape(s.MFAToken), nil)
		return
	}
	h.oauthDone(w, r, s.AccessToken+"&expires_in="+strconv.Itoa(s.ExpiresIn), nil)
}

// oauthDone sends the browser back to the app with the token, or an error,
// in the URL fragment: fragments never reach server logs.
func (h *handlers) oauthDone(w http.ResponseWriter, r *http.Request, token string, err error) {
	dest := "/#/oauth?token=" + token
	if err != nil {
		msg := "accesso non riuscito: riprova"
		var ve auth.ValidationError
		if errors.As(err, &ve) {
			msg = ve.Msg
		} else if errors.Is(err, auth.ErrSignupClosed) || errors.Is(err, auth.ErrNoWorkspace) {
			msg = err.Error()
		} else {
			slog.Error("oauth sign-in failed", "provider", chi.URLParam(r, "provider"), "err", err)
		}
		dest = "/#/oauth?error=" + url.QueryEscape(msg)
	}
	if h.o.Auth != nil && h.o.Auth.PublicURL != "" {
		dest = strings.TrimRight(h.o.Auth.PublicURL, "/") + dest
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, dest, http.StatusFound)
}
