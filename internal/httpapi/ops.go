package httpapi

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/webhook"
)

// Running the desk: time worked, two-step sign-in, API tokens, webhooks
// and the rights of the people in the directory (access and erasure).

// people lets through the requests of a person, not of an API token.
func (h *handlers) people(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if principal(r).Token {
			writeError(w, http.StatusForbidden, "operazione riservata alle persone: un token API non può farla")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ---------------------------------------------------------------- time

func (h *handlers) listTime(w http.ResponseWriter, r *http.Request) {
	list, err := h.o.Tickets.TimeEntries(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	total := 0
	for _, e := range list {
		total += e.Minutes
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "total": total})
}

func (h *handlers) addTime(w http.ResponseWriter, r *http.Request) {
	var in ticket.TimeInput
	if !decode(w, r, &in) {
		return
	}
	e, err := h.o.Tickets.AddTime(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (h *handlers) deleteTime(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Tickets.DeleteTime(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), principal(r).Can(auth.RoleAdmin)); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// timeReport sums the time worked in a period; ?format=csv downloads it.
func (h *handlers) timeReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now()
	tq := ticket.TimeQuery{From: q.Get("from"), To: q.Get("to"), Organization: q.Get("org"), Person: q.Get("person")}
	if tq.From == "" {
		tq.From = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	if tq.To == "" {
		tq.To = now.Format("2006-01-02")
	}
	rows, err := h.o.Tickets.TimeReport(r.Context(), tenantFrom(r), tq)
	if err != nil {
		fail(w, r, err)
		return
	}
	if q.Get("format") != "csv" {
		total, billable := 0, 0
		for _, x := range rows {
			total += x.Minutes
			billable += x.Billable
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": rows, "from": tq.From, "to": tq.To, "total": total, "billable": billable})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tempo-%s-%s.csv"`, tq.From, tq.To))
	_, _ = w.Write([]byte("\xEF\xBB\xBF")) // so that spreadsheets read the accents
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"Azienda", "Ticket", "Titolo", "Persona", "Minuti", "Minuti fatturabili", "Ore"})
	for _, x := range rows {
		_ = cw.Write([]string{safeCell(x.Organization), x.TicketKey, safeCell(x.Title), safeCell(x.Person),
			strconv.Itoa(x.Minutes), strconv.Itoa(x.Billable), strconv.FormatFloat(float64(x.Minutes)/60, 'f', 2, 64)})
	}
	cw.Flush()
}

// safeCell keeps a spreadsheet from reading a cell as a formula.
func safeCell(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
		return "'" + s
	}
	return s
}

// ---------------------------------------------------------------- two-step sign-in

func (h *handlers) loginMFA(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
		Code  string `json:"code"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.LoginTwoFactor(r.Context(), in.Token, in.Code)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) twoFactorStatus(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	me, err := h.o.Auth.Me(r.Context(), principal(r))
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	left, err := h.o.Auth.RecoveryCodesLeft(r.Context(), principal(r).UserID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"enabled": me.TwoFactor, "recoveryCodesLeft": left, "available": h.o.Auth.Box != nil})
}

func (h *handlers) twoFactorSetup(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	s, err := h.o.Auth.SetupTwoFactor(r.Context(), principal(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *handlers) twoFactorEnable(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	codes, err := h.o.Auth.EnableTwoFactor(r.Context(), principal(r), in.Code)
	if err != nil {
		fail(w, r, err)
		return
	}
	h.record(r, "auth.2fa_enabled", "person", principal(r).Email)
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (h *handlers) twoFactorDisable(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	if err := h.o.Auth.DisableTwoFactor(r.Context(), principal(r), in.Code); err != nil {
		fail(w, r, err)
		return
	}
	h.record(r, "auth.2fa_disabled", "person", principal(r).Email)
	w.WriteHeader(http.StatusNoContent)
}

// resetTwoFactor turns off the second step of a person who lost the phone.
func (h *handlers) resetTwoFactor(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	p, err := h.o.Admin.Person(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	was, err := h.o.Auth.ResetTwoFactor(r.Context(), tenantFrom(r), p.Email)
	if err != nil {
		fail(w, r, err)
		return
	}
	if was {
		h.record(r, "auth.2fa_reset", "person", p.ID)
	}
	writeJSON(w, http.StatusOK, map[string]bool{"wasEnabled": was})
}

// record writes an event of the access, which lives outside the tenant
// tables, into the tenant's log.
func (h *handlers) record(r *http.Request, action, entity, id string) {
	_ = h.o.Admin.Record(r.Context(), tenantFrom(r), actor(r), action, entity, id)
}

// ---------------------------------------------------------------- API tokens

func (h *handlers) listAPITokens(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	list, err := h.o.Auth.APITokens(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) createAPIToken(w http.ResponseWriter, r *http.Request) {
	var in auth.APITokenInput
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	t, err := h.o.Auth.CreateAPIToken(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	h.record(r, "api_token.created", "api_token", t.ID)
	writeJSON(w, http.StatusCreated, t)
}

func (h *handlers) revokeAPIToken(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	if err := h.o.Auth.RevokeAPIToken(r.Context(), tenantFrom(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	h.record(r, "api_token.revoked", "api_token", chi.URLParam(r, "id"))
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- webhooks

func (h *handlers) hooksOff(w http.ResponseWriter) bool {
	if h.o.Webhooks == nil {
		writeError(w, http.StatusNotImplemented, "webhook non disponibili")
		return true
	}
	return false
}

func (h *handlers) listWebhooks(w http.ResponseWriter, r *http.Request) {
	if h.hooksOff(w) {
		return
	}
	list, err := h.o.Webhooks.Hooks(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "events": webhook.Events, "encryption": h.o.Webhooks.Secrets != nil})
}

func (h *handlers) saveWebhook(w http.ResponseWriter, r *http.Request) {
	var in webhook.Hook
	if h.hooksOff(w) || !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	out, err := h.o.Webhooks.Save(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], out)
}

func (h *handlers) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	if h.hooksOff(w) {
		return
	}
	if err := h.o.Webhooks.Delete(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) testWebhook(w http.ResponseWriter, r *http.Request) {
	if h.hooksOff(w) {
		return
	}
	d, err := h.o.Webhooks.Test(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *handlers) rotateWebhook(w http.ResponseWriter, r *http.Request) {
	if h.hooksOff(w) {
		return
	}
	out, err := h.o.Webhooks.Rotate(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) webhookDeliveries(w http.ResponseWriter, r *http.Request) {
	if h.hooksOff(w) {
		return
	}
	list, err := h.o.Webhooks.Deliveries(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

// ---------------------------------------------------------------- privacy

// exportPerson downloads everything kept about a person (GDPR art. 15, 20).
func (h *handlers) exportPerson(w http.ResponseWriter, r *http.Request) {
	data, err := h.o.Admin.ExportPerson(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="dati-%s.json"`, data.Person.ID))
	writeJSON(w, http.StatusOK, data)
}

// forgetPerson erases a person (GDPR art. 17): the access to the
// workspace ends and the records keep a neutral label instead of them.
func (h *handlers) forgetPerson(w http.ResponseWriter, r *http.Request) {
	tenant := tenantFrom(r)
	p, err := h.o.Admin.Person(r.Context(), tenant, chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	if h.o.Auth != nil {
		if err := h.o.Auth.CheckMemberChange(r.Context(), tenant, p.Email, p.Email, p.Role, false); err != nil {
			fail(w, r, err)
			return
		}
		if _, err := h.o.Auth.SyncMember(r.Context(), tenant, "", p.Email, p.Name, p.Role, false); err != nil {
			fail(w, r, err)
			return
		}
	}
	out, err := h.o.Admin.ForgetPerson(r.Context(), tenant, actor(r), p.ID)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
