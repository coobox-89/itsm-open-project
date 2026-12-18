package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Working together on a ticket: following it, seeing who else has it open,
// and its checklist.

func (h *handlers) follow(w http.ResponseWriter, r *http.Request) {
	var in struct {
		On bool `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	list, err := h.o.Tickets.Follow(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.On)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"followers": list})
}

func (h *handlers) presence(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Editing bool `json:"editing"`
	}
	if !decode(w, r, &in) {
		return
	}
	list, err := h.o.Tickets.Presence(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.Editing)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"viewers": list})
}

func (h *handlers) leavePresence(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Tickets.Leave(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) addChecklist(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items []string `json:"items"`
	}
	if !decode(w, r, &in) {
		return
	}
	list, err := h.o.Tickets.AddChecklist(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.Items)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) applyChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	list, err := h.o.Tickets.ApplyTemplate(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "template"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) checkItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Done bool `json:"done"`
	}
	if !decode(w, r, &in) {
		return
	}
	c, err := h.o.Tickets.CheckItem(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.Done)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *handlers) deleteItem(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Tickets.DeleteItem(r.Context(), tenantFrom(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listChecklistTemplates(w http.ResponseWriter, r *http.Request) {
	list, err := h.o.Tickets.ChecklistTemplates(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	var in ticket.ChecklistTemplate
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	c, err := h.o.Tickets.SaveChecklistTemplate(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	status := http.StatusOK
	if chi.URLParam(r, "id") == "" {
		status = http.StatusCreated
	}
	writeJSON(w, status, c)
}

func (h *handlers) deleteChecklistTemplate(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Tickets.DeleteChecklistTemplate(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
