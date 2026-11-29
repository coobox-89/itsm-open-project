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

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Options configure the HTTP server.
type Options struct {
	Tickets *ticket.Service
	Admin   *admin.Service
	// AIProvider and AIModel describe the configured provider, shown read-only in the console.
	AIProvider, AIModel string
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
	r.Use(middleware.RequestID, middleware.Recoverer, securityHeaders)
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
			r.Post("/tickets/{id}/comments", h.comment)
			r.Post("/ai-interactions/{id}/decision", h.decide)
			r.Get("/categories", h.listCategories)
			r.Get("/people", h.listPeople)
			r.Route("/admin", func(r chi.Router) {
				r.Get("/ai/providers", h.aiProviders)
				r.Get("/ai/connections", h.aiConnections)
				r.Post("/ai/connections", h.saveAIConnection)
				r.Put("/ai/connections/{id}", h.saveAIConnection)
				r.Delete("/ai/connections/{id}", h.deleteAIConnection)
				r.Post("/ai/connections/{id}/test", h.testAIConnection)
				r.Post("/ai/active", h.activateAIConnection)
				r.Get("/settings", h.getSettings)
				r.Put("/settings", h.putSettings)
				r.Post("/categories", h.saveCategory)
				r.Put("/categories/{id}", h.saveCategory)
				r.Delete("/categories/{id}", h.deleteCategory)
				r.Post("/people", h.savePerson)
				r.Put("/people/{id}", h.savePerson)
				r.Get("/audit", h.audit)
				r.Get("/system", h.system)
			})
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

func (h *handlers) session(w http.ResponseWriter, r *http.Request) {
	org := ""
	assistant, autoSuggest := true, false
	if h.o.DevTenantID != "" && h.o.Admin != nil {
		if s, err := h.o.Admin.Settings(r.Context(), h.o.DevTenantID); err == nil {
			org, assistant, autoSuggest = s.Organization, s.Assistant.Enabled, s.Assistant.SuggestOnNew
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":    h.o.DevTenantID != "",
		"devMode":          h.o.DevTenantID != "",
		"user":             map[string]string{"name": "Giulia Ferri", "role": "admin"},
		"organization":     org,
		"aiEnabled":        h.aiEnabled(r),
		"assistantEnabled": assistant,
		"suggestOnNew":     autoSuggest,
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
	if h.o.Admin != nil {
		if st, err := h.o.Admin.Settings(r.Context(), tenantFrom(r)); err == nil && !st.Assistant.Enabled {
			writeError(w, http.StatusForbidden, "l'assistente è disattivato nella console di amministrazione")
			return
		}
	}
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

func (h *handlers) comment(w http.ResponseWriter, r *http.Request) {
	var in ticket.CommentInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.AddComment(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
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

func actor(*http.Request) string { return "Giulia Ferri" }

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
	var ae admin.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.As(err, &ae):
		writeError(w, http.StatusUnprocessableEntity, ae.Msg)
	case errors.Is(err, ticket.ErrNotFound), errors.Is(err, admin.ErrNotFound):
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
