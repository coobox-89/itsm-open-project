package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ai"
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

// system describes the installation and the AI provider in use for the tenant.
func (h *handlers) system(w http.ResponseWriter, r *http.Request) {
	provider, model, source := h.o.AIProvider, h.o.AIModel, "installation"
	if provider == "" {
		provider, model, source = "none", "regole locali", "none"
	}
	if h.o.Admin != nil {
		if cs, err := h.o.Admin.AIConnections(r.Context(), tenantFrom(r)); err == nil {
			for _, c := range cs {
				if c.Active {
					provider, model, source = c.Provider, c.Model, "tenant"
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version":        Version,
		"aiProvider":     provider,
		"aiModel":        model,
		"aiSource":       source,
		"aiEnabled":      provider != "none",
		"secretsReady":   h.o.Admin != nil && h.o.Admin.Secrets != nil,
		"installAI":      h.o.AIProvider,
		"installAIModel": h.o.AIModel,
	})
}

// aiEnabled reports whether a model (installation default or tenant connection) is in use.
func (h *handlers) aiEnabled(r *http.Request) bool {
	if h.o.AIEnabled {
		return true
	}
	if h.o.Admin == nil || h.o.DevTenantID == "" {
		return false
	}
	cs, err := h.o.Admin.AIConnections(r.Context(), h.o.DevTenantID)
	if err != nil {
		return false
	}
	for _, c := range cs {
		if c.Active {
			return true
		}
	}
	return false
}

func (h *handlers) aiProviders(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"items": ai.Catalog})
}

func (h *handlers) aiConnections(w http.ResponseWriter, r *http.Request) {
	cs, err := h.o.Admin.AIConnections(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": cs})
}

func (h *handlers) saveAIConnection(w http.ResponseWriter, r *http.Request) {
	var in admin.AIConnectionInput
	if !decode(w, r, &in) {
		return
	}
	id := chi.URLParam(r, "id")
	c, err := h.o.Admin.SaveAIConnection(r.Context(), tenantFrom(r), actor(r), id, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if id == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, c)
}

func (h *handlers) deleteAIConnection(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Admin.DeleteAIConnection(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) testAIConnection(w http.ResponseWriter, r *http.Request) {
	res, err := h.o.Admin.TestAIConnection(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *handlers) activateAIConnection(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.o.Admin.ActivateAIConnection(r.Context(), tenantFrom(r), actor(r), in.ID); err != nil {
		fail(w, r, err)
		return
	}
	h.aiConnections(w, r)
}

// Version is set at build time with -ldflags.
var Version = "0.1.0-demo"
