package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
)

func (h *handlers) getSettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.o.Admin.Settings(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) putSettings(w http.ResponseWriter, r *http.Request) {
	var in admin.Settings
	if !decode(w, r, &in) {
		return
	}
	s, err := h.o.Admin.SaveSettings(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) listCategories(w http.ResponseWriter, r *http.Request) {
	cs, err := h.o.Admin.Categories(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": cs})
}

func (h *handlers) saveCategory(w http.ResponseWriter, r *http.Request) {
	var in admin.Category
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	c, err := h.o.Admin.SaveCategory(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if chi.URLParam(r, "id") == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, c)
}

func (h *handlers) deleteCategory(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Admin.DeleteCategory(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listPeople(w http.ResponseWriter, r *http.Request) {
	ps, err := h.o.Admin.People(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ps})
}

func (h *handlers) savePerson(w http.ResponseWriter, r *http.Request) {
	var in admin.Person
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	p, err := h.o.Admin.SavePerson(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if chi.URLParam(r, "id") == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, p)
}

func (h *handlers) audit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	ev, err := h.o.Admin.Audit(r.Context(), tenantFrom(r), limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ev})
}

// system describes the installation: version and the AI provider set by the operator.
func (h *handlers) system(w http.ResponseWriter, _ *http.Request) {
	provider, model := h.o.AIProvider, h.o.AIModel
	if provider == "" {
		provider, model = "none", "regole locali"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":    Version,
		"aiProvider": provider,
		"aiModel":    model,
		"aiEnabled":  h.o.AIEnabled,
		"providers":  []string{"openai", "anthropic", "mistral", "ollama", "openai-compatible"},
	})
}

// Version is set at build time with -ldflags.
var Version = "0.1.0-demo"
