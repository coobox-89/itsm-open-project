// Package httpapi exposes the public REST API (see api/openapi.yaml).
// The web UI uses exactly these endpoints: there is no private API.
package httpapi

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Options configure the HTTP server.
type Options struct {
	Tickets *ticket.Service
	// DevTenantID enables the development login: every request runs as this
	// tenant. Real authentication (OIDC) replaces it in the next slice.
	DevTenantID string
	AIEnabled   bool
	// Web holds the built single-page app; nil serves the API only.
	Web fs.FS
}

// New builds the router.
func New(o Options) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Recoverer, securityHeaders)
	r.Use(middleware.Timeout(60 * time.Second))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	h := &handlers{o: o}
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.AllowContentType("application/json"))
		r.Get("/session", h.session)
		r.Group(func(r chi.Router) {
			r.Use(h.tenant)
			r.Get("/tickets", h.listTickets)
			r.Post("/tickets", h.createTicket)
			r.Get("/tickets/{id}", h.getTicket)
			r.Patch("/tickets/{id}", h.updateTicket)
			r.Post("/tickets/{id}/suggestions", h.suggest)
			r.Post("/tickets/{id}/survey", h.survey)
			r.Post("/ai-interactions/{id}/decision", h.decide)
		})
	})

	if o.Web != nil {
		r.Handle("/*", spa(o.Web))
	}
	return r
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// spa serves static files and falls back to index.html for client routes.
func spa(web fs.FS) http.Handler {
	files := http.FileServer(http.FS(web))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(web, p); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

type ctxKey struct{}

type handlers struct{ o Options }

func (h *handlers) tenant(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.o.DevTenantID == "" {
			writeError(w, http.StatusUnauthorized, "autenticazione non configurata")
			return
		}
		next.ServeHTTP(w, r.WithContext(withTenant(r.Context(), h.o.DevTenantID)))
	})
}

func (h *handlers) session(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": h.o.DevTenantID != "",
		"devMode":       h.o.DevTenantID != "",
		"user":          map[string]string{"name": "Agente demo"},
		"aiEnabled":     h.o.AIEnabled,
	})
}

func (h *handlers) listTickets(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ts, err := h.o.Tickets.List(r.Context(), tenantFrom(r), limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	if ts == nil {
		ts = []ticket.Ticket{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ts})
}

func (h *handlers) createTicket(w http.ResponseWriter, r *http.Request) {
	var in ticket.CreateInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.Create(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (h *handlers) getTicket(w http.ResponseWriter, r *http.Request) {
	t, err := h.o.Tickets.Get(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	var in ticket.UpdateInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.Update(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) suggest(w http.ResponseWriter, r *http.Request) {
	res, err := h.o.Tickets.Suggest(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *handlers) survey(w http.ResponseWriter, r *http.Request) {
	var in ticket.Survey
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.SubmitSurvey(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) decide(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Decision string `json:"decision"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.o.Tickets.Decide(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.Decision); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func actor(*http.Request) string { return "agente-demo" }

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "JSON non valido: "+err.Error())
		return false
	}
	return true
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	var ve ticket.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.Is(err, ticket.ErrNotFound):
		writeError(w, http.StatusNotFound, "non trovato")
	default:
		slog.Error("request failed", "path", r.URL.Path, "request_id", middleware.GetReqID(r.Context()), "err", err)
		writeError(w, http.StatusInternalServerError, "errore interno")
	}
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
