package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// The assistant on a ticket: writing tools, the summary of the
// conversation and similar tickets.

// assistantOff answers 403 when the administrators switched the assistant off.
func (h *handlers) assistantOff(w http.ResponseWriter, r *http.Request) bool {
	if h.o.Admin != nil {
		if st, err := h.o.Admin.Settings(r.Context(), tenantFrom(r)); err == nil && !st.Assistant.Enabled {
			writeError(w, http.StatusForbidden, "l'assistente è disattivato nella console di amministrazione")
			return true
		}
	}
	return false
}

func (h *handlers) rewrite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Action string `json:"action"`
		Text   string `json:"text"`
	}
	if h.assistantOff(w, r) || !decode(w, r, &in) {
		return
	}
	out, err := h.o.Tickets.Rewrite(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), in.Action, in.Text)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"text": out})
}

func (h *handlers) summarize(w http.ResponseWriter, r *http.Request) {
	if h.assistantOff(w, r) {
		return
	}
	out, err := h.o.Tickets.Summarize(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"summary": out})
}

func (h *handlers) similar(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := h.o.Tickets.SimilarTickets(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
