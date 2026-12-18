package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/kb"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// modules answers 503 when the CMDB or the knowledge base are not wired
// (an API-only test server).
func (h *handlers) modules(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.o.CMDB == nil || h.o.KB == nil {
			writeError(w, http.StatusServiceUnavailable, "modulo non disponibile")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func pageArgs(r *http.Request) (limit, offset int) {
	limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	return
}

// syncCI links the configuration item named in the ticket's ITIL card.
func (h *handlers) syncCI(r *http.Request, t ticket.Ticket) {
	if h.o.CMDB == nil || t.Fields["ci"] == "" {
		return
	}
	if err := h.o.CMDB.SyncCIField(r.Context(), tenantFrom(r), t); err != nil {
		slog.Warn("link of the ticket CI failed", "ticket", t.ID, "err", err)
	}
}

func (h *handlers) listCIs(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := cmdb.CIQuery{Q: v.Get("q"), Type: v.Get("type"), Status: v.Get("status")}
	q.Limit, q.Offset = pageArgs(r)
	page, err := h.o.CMDB.ListCIs(r.Context(), tenantFrom(r), q)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handlers) getCI(w http.ResponseWriter, r *http.Request) {
	c, err := h.o.CMDB.GetCI(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *handlers) saveCI(w http.ResponseWriter, r *http.Request) {
	var in cmdb.CI
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	c, err := h.o.CMDB.SaveCI(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if in.ID == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, c)
}

func (h *handlers) deleteCI(w http.ResponseWriter, r *http.Request) {
	if err := h.o.CMDB.DeleteCI(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) addRelation(w http.ResponseWriter, r *http.Request) {
	var in cmdb.RelationInput
	if !decode(w, r, &in) {
		return
	}
	rel, err := h.o.CMDB.AddRelation(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, rel)
}

func (h *handlers) deleteRelation(w http.ResponseWriter, r *http.Request) {
	if err := h.o.CMDB.DeleteRelation(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listAssets(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := cmdb.AssetQuery{Q: v.Get("q"), Category: v.Get("category"), Status: v.Get("status"), AssignedTo: v.Get("assignedTo"), Warranty: v.Get("warranty")}
	q.Limit, q.Offset = pageArgs(r)
	page, err := h.o.CMDB.ListAssets(r.Context(), tenantFrom(r), q)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handlers) getAsset(w http.ResponseWriter, r *http.Request) {
	a, err := h.o.CMDB.GetAsset(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *handlers) saveAsset(w http.ResponseWriter, r *http.Request) {
	var in cmdb.Asset
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	a, err := h.o.CMDB.SaveAsset(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if in.ID == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, a)
}

func (h *handlers) deleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := h.o.CMDB.DeleteAsset(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// myAssets lists the assets assigned to the signed-in person.
func (h *handlers) myAssets(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	items, err := h.o.CMDB.AssetsOf(r.Context(), p.TenantID, p.Name, p.Email)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handlers) ticketLinks(w http.ResponseWriter, r *http.Request) {
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	links, err := h.o.CMDB.TicketLinks(r.Context(), tenantFrom(r), t)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, links)
}

// linkTicket links a CI or an asset to a ticket. A requester may only link
// an asset assigned to them to a ticket of theirs, when opening it.
func (h *handlers) linkTicket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if !decode(w, r, &in) {
		return
	}
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	p := principal(r)
	if !p.Can(auth.RoleAgent) {
		mine, err := h.o.CMDB.AssetsOf(r.Context(), p.TenantID, p.Name, p.Email)
		if err != nil {
			fail(w, r, err)
			return
		}
		allowed := false
		for _, a := range mine {
			allowed = allowed || (in.Kind == cmdb.LinkAsset && strings.EqualFold(a.ID, in.ID))
		}
		if !allowed {
			writeError(w, http.StatusForbidden, "puoi collegare solo un dispositivo che ti è stato assegnato")
			return
		}
	}
	if err := h.o.CMDB.Link(r.Context(), p.TenantID, actor(r), t.ID, in.Kind, in.ID); err != nil {
		fail(w, r, err)
		return
	}
	links, err := h.o.CMDB.TicketLinks(r.Context(), p.TenantID, t)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, links)
}

func (h *handlers) unlinkTicket(w http.ResponseWriter, r *http.Request) {
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	if err := h.o.CMDB.Unlink(r.Context(), tenantFrom(r), actor(r), t.ID, chi.URLParam(r, "kind"), chi.URLParam(r, "target")); err != nil {
		fail(w, r, err)
		return
	}
	links, err := h.o.CMDB.TicketLinks(r.Context(), tenantFrom(r), t)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, links)
}

// public tells whether the reader sees only the articles for requesters.
func public(r *http.Request) bool { return !principal(r).Can(auth.RoleAgent) }

func (h *handlers) listArticles(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := kb.Query{Q: v.Get("q"), Category: v.Get("category"), Public: public(r), Review: v.Get("review") == "true"}
	if !q.Public {
		q.Status = v.Get("status")
	}
	q.Limit, q.Offset = pageArgs(r)
	page, err := h.o.KB.List(r.Context(), tenantFrom(r), q)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *handlers) getArticle(w http.ResponseWriter, r *http.Request) {
	d, err := h.o.KB.Get(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), voter(r), public(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (h *handlers) saveArticle(w http.ResponseWriter, r *http.Request) {
	var in kb.Article
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	if in.ID != "" {
		in.TicketID = ""
	}
	d, err := h.o.KB.Save(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	code := http.StatusOK
	if in.ID == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, d)
}

func (h *handlers) deleteArticle(w http.ResponseWriter, r *http.Request) {
	if err := h.o.KB.Delete(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// voter identifies a reader for the "was it useful?" vote.
func voter(r *http.Request) string {
	p := principal(r)
	if p.Email != "" {
		return p.Email
	}
	return p.Name
}

func (h *handlers) voteArticle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Helpful bool `json:"helpful"`
	}
	if !decode(w, r, &in) {
		return
	}
	a, err := h.o.KB.Vote(r.Context(), tenantFrom(r), voter(r), chi.URLParam(r, "id"), in.Helpful, public(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// suggestArticles finds the articles that may answer a text, e.g. while a
// requester describes a problem before opening a ticket.
func (h *handlers) suggestArticles(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	limit, _ := strconv.Atoi(v.Get("limit"))
	items, err := h.o.KB.Suggest(r.Context(), tenantFrom(r), v.Get("q"), v.Get("category"), public(r), nil, limit)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *handlers) ticketKnowledge(w http.ResponseWriter, r *http.Request) {
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	k, err := h.o.KB.ForTicket(r.Context(), tenantFrom(r), t, public(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, k)
}

func (h *handlers) linkArticle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ArticleID string `json:"articleId"`
	}
	if !decode(w, r, &in) {
		return
	}
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	if err := h.o.KB.Link(r.Context(), tenantFrom(r), actor(r), t.ID, in.ArticleID); err != nil {
		fail(w, r, err)
		return
	}
	k, err := h.o.KB.ForTicket(r.Context(), tenantFrom(r), t, false)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, k)
}

func (h *handlers) unlinkArticle(w http.ResponseWriter, r *http.Request) {
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	if err := h.o.KB.Unlink(r.Context(), tenantFrom(r), actor(r), t.ID, chi.URLParam(r, "article")); err != nil {
		fail(w, r, err)
		return
	}
	k, err := h.o.KB.ForTicket(r.Context(), tenantFrom(r), t, false)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, k)
}
