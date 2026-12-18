package httpapi

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Contracts and reports: SLA plans per company, fields of the tenant's
// own, the ticket report by team and the alarms of monitoring systems.

// ---------------------------------------------------------------- custom fields

func (h *handlers) listCustomFields(w http.ResponseWriter, r *http.Request) {
	list, err := h.o.Tickets.CustomFields(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "kinds": ticket.CustomKinds})
}

func (h *handlers) saveCustomField(w http.ResponseWriter, r *http.Request) {
	var in ticket.CustomField
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	c, err := h.o.Tickets.SaveCustomField(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	status := http.StatusOK
	if in.ID == "" {
		status = http.StatusCreated
	}
	writeJSON(w, status, c)
}

func (h *handlers) deleteCustomField(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Tickets.DeleteCustomField(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- SLA plans

func (h *handlers) listSLAPlans(w http.ResponseWriter, r *http.Request) {
	list, err := h.o.Admin.SLAPlans(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveSLAPlan(w http.ResponseWriter, r *http.Request) {
	var in admin.SLAPlan
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	p, err := h.o.Admin.SaveSLAPlan(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	status := http.StatusOK
	if in.ID == "" {
		status = http.StatusCreated
	}
	writeJSON(w, status, p)
}

func (h *handlers) deleteSLAPlan(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Admin.DeleteSLAPlan(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- report

var reportHeads = map[string]string{"team": "Team", "assignee": "Assegnatario", "organization": "Azienda", "category": "Categoria", "type": "Tipo"}

var typeNames = map[string]string{"incident": "Incident", "request": "Service request", "problem": "Problem", "change": "Change"}

// ticketReport counts the tickets of a period by group; ?format=csv
// downloads it.
func (h *handlers) ticketReport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := time.Now()
	rq := ticket.ReportQuery{From: q.Get("from"), To: q.Get("to"), By: q.Get("by")}
	if rq.By == "" {
		rq.By = "team"
	}
	if rq.From == "" {
		rq.From = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	}
	if rq.To == "" {
		rq.To = now.Format("2006-01-02")
	}
	rows, err := h.o.Tickets.Report(r.Context(), tenantFrom(r), rq)
	if err != nil {
		fail(w, r, err)
		return
	}
	if q.Get("format") != "csv" {
		writeJSON(w, http.StatusOK, map[string]any{"items": rows, "from": rq.From, "to": rq.To, "by": rq.By})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="ticket-%s-%s-%s.csv"`, rq.By, rq.From, rq.To))
	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{reportHeads[rq.By], "Aperti", "Risolti", "Ancora aperti", "Fuori SLA", "Ore medie di risoluzione", "Ore lavorate"})
	for _, x := range rows {
		g := x.Group
		if rq.By == "type" && typeNames[g] != "" {
			g = typeNames[g]
		}
		if g == "" {
			g = "(nessuno)"
		}
		_ = cw.Write([]string{safeCell(g), strconv.Itoa(x.Opened), strconv.Itoa(x.Resolved), strconv.Itoa(x.Open), strconv.Itoa(x.Breached),
			strings.Replace(strconv.FormatFloat(x.AvgHours, 'f', 1, 64), ".", ",", 1),
			strings.Replace(strconv.FormatFloat(float64(x.Minutes)/60, 'f', 2, 64), ".", ",", 1)})
	}
	cw.Flush()
}

// ---------------------------------------------------------------- alarms

// alarmPayload is either one alarm or a notice in the Alertmanager format
// (a list of alerts with labels and annotations).
type alarmPayload struct {
	ticket.Alarm
	Status string `json:"status"`
	Alerts []struct {
		Status      string            `json:"status"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
		Fingerprint string            `json:"fingerprint"`
	} `json:"alerts"`
}

func firstOf(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func (p alarmPayload) alarms() []ticket.Alarm {
	if len(p.Alerts) == 0 {
		a := p.Alarm
		if a.State == "" {
			a.State = p.Status
		}
		return []ticket.Alarm{a}
	}
	out := []ticket.Alarm{}
	for _, x := range p.Alerts {
		title := firstOf(x.Annotations, "summary", "title")
		if title == "" {
			title = firstOf(x.Labels, "alertname")
			if inst := firstOf(x.Labels, "instance"); inst != "" {
				title += " su " + inst
			}
		}
		key := x.Fingerprint
		if key == "" {
			key = firstOf(x.Labels, "alertname") + "|" + firstOf(x.Labels, "instance")
		}
		out = append(out, ticket.Alarm{Key: "am:" + key, State: x.Status, Title: title,
			Description: firstOf(x.Annotations, "description", "message"),
			Severity:    firstOf(x.Labels, "severity", "priority"), Service: firstOf(x.Labels, "service", "job"),
			CI: firstOf(x.Labels, "ci", "instance", "host"), Source: "Alertmanager"})
	}
	return out
}

func (h *handlers) alarm(w http.ResponseWriter, r *http.Request) {
	var in alarmPayload
	if !decode(w, r, &in) {
		return
	}
	list := in.alarms()
	if len(list) > 50 {
		fail(w, r, ticket.ValidationError{Msg: "al massimo 50 allarmi per chiamata"})
		return
	}
	out := []ticket.AlarmResult{}
	for _, a := range list {
		res, err := h.o.Tickets.RaiseAlarm(r.Context(), tenantFrom(r), a)
		if err != nil {
			fail(w, r, err)
			return
		}
		out = append(out, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}
