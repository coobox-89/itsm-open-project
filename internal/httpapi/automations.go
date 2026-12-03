package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// failAuto maps the errors of the automation service, then falls back to fail.
func failAuto(w http.ResponseWriter, r *http.Request, err error) {
	var ve automation.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.Is(err, automation.ErrNotFound):
		writeError(w, http.StatusNotFound, "non trovato")
	case errors.Is(err, automation.ErrDecided):
		writeError(w, http.StatusConflict, "questa richiesta ha già ricevuto una risposta")
	default:
		fail(w, r, err)
	}
}

func (h *handlers) automationsReady(w http.ResponseWriter) bool {
	if h.o.Automations == nil {
		writeError(w, http.StatusServiceUnavailable, "workflow non disponibili")
		return false
	}
	return true
}

func (h *handlers) listAutomations(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	list, err := h.o.Automations.List(r.Context(), tenantFrom(r))
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveAutomation(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	var in struct {
		Name    string           `json:"name"`
		Enabled bool             `json:"enabled"`
		Graph   automation.Graph `json:"graph"`
	}
	if !decode(w, r, &in) {
		return
	}
	id := chi.URLParam(r, "id")
	a, err := h.o.Automations.Save(r.Context(), tenantFrom(r), actor(r), automation.Automation{ID: id, Name: in.Name, Enabled: in.Enabled, Graph: in.Graph})
	if err != nil {
		failAuto(w, r, err)
		return
	}
	code := http.StatusOK
	if id == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, a)
}

func (h *handlers) deleteAutomation(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	if err := h.o.Automations.Delete(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		failAuto(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) automationRuns(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	runs, err := h.o.Automations.Runs(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), "", limit)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": runs})
}

// ticketAutomations shows agents what the workflows did on a ticket.
func (h *handlers) ticketAutomations(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	id := chi.URLParam(r, "id")
	runs, err := h.o.Automations.Runs(r.Context(), tenantFrom(r), "", id, 50)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	approvals, err := h.o.Automations.TicketApprovals(r.Context(), tenantFrom(r), id)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"runs": runs, "approvals": approvals})
}

func (h *handlers) outbox(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := h.o.Automations.Outbox(r.Context(), tenantFrom(r), limit)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "smtp": h.o.SMTPConfigured})
}

func (h *handlers) myApprovals(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	p := principal(r)
	list, err := h.o.Automations.Approvals(r.Context(), p.TenantID, p.Email)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) decideApproval(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	var in automation.Decision
	if !decode(w, r, &in) {
		return
	}
	p := principal(r)
	a, err := h.o.Automations.DecideAsUser(r.Context(), p.TenantID, chi.URLParam(r, "id"), p.Email, p.Name, in)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// approvalByToken serves the page an approver opens from the email, without
// signing in: the secret in the link is the credential.
func (h *handlers) approvalByToken(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	a, err := h.o.Automations.ApprovalByToken(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *handlers) decideByToken(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	var in automation.Decision
	if !decode(w, r, &in) {
		return
	}
	a, err := h.o.Automations.DecideByToken(r.Context(), chi.URLParam(r, "token"), in)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *handlers) notifications(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	p := principal(r)
	list, unread, err := h.o.Automations.Notifications(r.Context(), p.TenantID, p.Email)
	if err != nil {
		failAuto(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "unread": unread})
}

func (h *handlers) readNotifications(w http.ResponseWriter, r *http.Request) {
	if !h.automationsReady(w) {
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	p := principal(r)
	if err := h.o.Automations.MarkRead(r.Context(), p.TenantID, p.Email, in.ID); err != nil {
		failAuto(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) automationTemplates(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	writeJSON(w, http.StatusOK, map[string]any{"items": automation.Templates(p.Name, p.Email, "")})
}

// processMode is the model a process request is about: the one asked, or
// the tenant's current one.
func (h *handlers) processMode(r *http.Request) (string, error) {
	if m := r.URL.Query().Get("mode"); m != "" {
		if !ticket.ValidMode(m) {
			return "", ticket.ValidationError{Msg: "modello non valido: usa itil o swarming"}
		}
		return m, nil
	}
	mode, _, err := h.o.Tickets.TenantWorkflows(r.Context(), tenantFrom(r))
	return mode, err
}

func (h *handlers) getProcess(w http.ResponseWriter, r *http.Request) {
	mode, err := h.processMode(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	wf, err := h.o.Tickets.Process(r.Context(), tenantFrom(r), chi.URLParam(r, "type"), mode)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (h *handlers) saveProcess(w http.ResponseWriter, r *http.Request) {
	mode, err := h.processMode(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	var in struct {
		Graph ticket.ProcessGraph `json:"graph"`
	}
	if !decode(w, r, &in) {
		return
	}
	wf, err := h.o.Tickets.SaveProcess(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "type"), mode, in.Graph)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (h *handlers) resetProcess(w http.ResponseWriter, r *http.Request) {
	mode, err := h.processMode(r)
	if err != nil {
		fail(w, r, err)
		return
	}
	wf, err := h.o.Tickets.ResetProcess(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "type"), mode)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}
