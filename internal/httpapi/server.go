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

	"github.com/coobox-89/itsm-open-project/api"
	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/desk"
	"github.com/coobox-89/itsm-open-project/internal/inbound"
	"github.com/coobox-89/itsm-open-project/internal/kb"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/webhook"
)

// Options configure the HTTP server.
type Options struct {
	Tickets *ticket.Service
	Admin   *admin.Service
	// AIProvider and AIModel describe the configured provider, shown read-only in the console.
	AIProvider, AIModel string
	// Auth signs people in; nil leaves every API closed.
	Auth      *auth.Service
	AIEnabled bool
	// Web holds the built single-page app; nil serves the API only.
	Web fs.FS
	// AuthRateLimit is how many sign-in attempts one address may make per
	// minute; zero means 20.
	AuthRateLimit int
	// Automations runs the workflows drawn in the editor; nil turns them off.
	Automations *automation.Service
	// SMTPConfigured tells the console whether emails leave the outbox.
	SMTPConfigured bool
	// CMDB keeps configuration items and assets; KB the knowledge base.
	CMDB *cmdb.Service
	KB   *kb.Service
	// Webhooks posts ticket events to other systems; nil turns them off.
	Webhooks *webhook.Service
	// Desk holds canned responses, macros and signatures; nil turns them off.
	Desk *desk.Service
	// Inbound reads the mailboxes that open tickets; nil turns them off.
	Inbound *inbound.Service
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
		// JSON everywhere; files are uploaded as multipart forms.
		r.Use(middleware.AllowContentType("application/json", "multipart/form-data"))
		r.Get("/openapi.yaml", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
			_, _ = w.Write(api.OpenAPI)
		})
		r.Get("/auth/providers", h.authProviders)
		r.Group(func(r chi.Router) {
			limit := o.AuthRateLimit
			if limit <= 0 {
				limit = 20
			}
			r.Use(newLimiter(limit, time.Minute).middleware)
			r.Post("/auth/register", h.register)
			r.Post("/auth/login", h.login)
			r.Post("/auth/login/mfa", h.loginMFA)
			r.Post("/auth/demo", h.demoLogin)
			r.Get("/auth/oauth/{provider}/start", h.oauthStart)
			r.Get("/auth/oauth/{provider}/callback", h.oauthCallback)
			// The approver answers from the email link without signing in.
			r.Get("/approvals/token/{token}", h.approvalByToken)
			r.Post("/approvals/token/{token}/decision", h.decideByToken)
			// Invites and forgotten passwords: the link sets the password.
			r.Post("/auth/password/forgot", h.forgotPassword)
			r.Get("/auth/password/{token}", h.passwordLink)
			r.Post("/auth/password/{token}", h.setPassword)
		})
		r.Group(func(r chi.Router) {
			r.Use(h.authn)
			r.With(h.people).Get("/auth/me", h.me)
			r.With(h.people).Post("/auth/logout", h.logout)
			r.With(h.people).Post("/auth/switch", h.switchWorkspace)
			// Two-step sign-in, for people (not API tokens).
			r.With(h.people).Get("/auth/2fa", h.twoFactorStatus)
			r.With(h.people).Post("/auth/2fa/setup", h.twoFactorSetup)
			r.With(h.people).Post("/auth/2fa/enable", h.twoFactorEnable)
			r.With(h.people).Post("/auth/2fa/disable", h.twoFactorDisable)
			r.Get("/session", h.session)
			r.Get("/categories", h.listCategories)
			r.Get("/workflows", h.workflows)
			// Requesters reach these too, limited to their own tickets.
			r.Get("/tickets", h.listTickets)
			r.Get("/stats", h.stats)
			r.With(h.people).Get("/views", h.listViews)
			r.With(h.people).Post("/views", h.saveView)
			r.With(h.people).Delete("/views/{id}", h.deleteView)
			r.Post("/tickets", h.createTicket)
			r.Get("/tickets/{id}", h.getTicket)
			r.Post("/tickets/{id}/survey", h.survey)
			r.Post("/tickets/{id}/comments", h.comment)
			r.Get("/approvals", h.myApprovals)
			r.Post("/approvals/{id}/decision", h.decideApproval)
			r.Get("/notifications", h.notifications)
			r.Post("/notifications/read", h.readNotifications)
			// Files: requesters reach the ones of their own tickets.
			// Companies and tags: requesters get an empty list.
			r.Get("/organizations", h.listOrganizations)
			r.Get("/tags", h.listTags)
			r.Post("/tickets/{id}/attachments", h.uploadAttachment)
			r.Get("/attachments/{id}", h.downloadAttachment)
			r.Delete("/attachments/{id}", h.deleteAttachment)
			// Knowledge base: requesters read the published public articles.
			r.Group(func(r chi.Router) {
				r.Use(h.modules)
				r.Get("/kb/articles", h.listArticles)
				r.Get("/kb/articles/{id}", h.getArticle)
				r.Post("/kb/articles/{id}/vote", h.voteArticle)
				r.Get("/kb/suggest", h.suggestArticles)
				r.Get("/tickets/{id}/knowledge", h.ticketKnowledge)
				r.Get("/me/assets", h.myAssets)
				r.Post("/tickets/{id}/cmdb", h.linkTicket)
			})
			r.Group(func(r chi.Router) {
				r.Use(require(auth.RoleAgent))
				r.Patch("/tickets/{id}", h.updateTicket)
				r.Post("/tickets/{id}/swarm", h.joinSwarm)
				r.Delete("/tickets/{id}/swarm", h.leaveSwarm)
				r.Get("/tickets/{id}/automations", h.ticketAutomations)
				r.Post("/tickets/{id}/suggestions", h.suggest)
				r.Post("/ai-interactions/{id}/decision", h.decide)
				r.Get("/people", h.listPeople)
				r.Post("/tickets/{id}/links", h.addLink)
				r.Delete("/tickets/{id}/links/{other}", h.removeLink)
				r.Post("/tickets/{id}/merge", h.mergeTicket)
				r.Post("/tickets/{id}/macros/{macro}", h.applyMacro)
				r.Get("/responses", h.listResponses)
				r.Get("/macros", h.listMacros)
				r.Get("/signature", h.mySignature)
				r.Get("/tickets/{id}/time", h.listTime)
				r.Post("/tickets/{id}/time", h.addTime)
				r.Delete("/time/{id}", h.deleteTime)
				r.Get("/reports/time", h.timeReport)
				r.Get("/reports/tickets", h.ticketReport)
				// Monitoring systems open and close incidents with an API token.
				r.Post("/alarms", h.alarm)
				r.Post("/tickets/{id}/follow", h.follow)
				r.Post("/tickets/{id}/presence", h.presence)
				r.Delete("/tickets/{id}/presence", h.leavePresence)
				r.Post("/tickets/{id}/checklist", h.addChecklist)
				r.Post("/tickets/{id}/checklist/templates/{template}", h.applyChecklistTemplate)
				r.Patch("/checklist/{id}", h.checkItem)
				r.Delete("/checklist/{id}", h.deleteItem)
				r.Get("/checklist-templates", h.listChecklistTemplates)
				r.Post("/tickets/{id}/ai/rewrite", h.rewrite)
				r.Post("/tickets/{id}/ai/summary", h.summarize)
				r.Get("/tickets/{id}/similar", h.similar)
				// Assistants and agents work the desk through the Model Context Protocol.
				r.Post("/mcp", h.mcp)
				r.Group(func(r chi.Router) {
					r.Use(h.modules)
					r.Get("/tickets/{id}/cmdb", h.ticketLinks)
					r.Delete("/tickets/{id}/cmdb/{kind}/{target}", h.unlinkTicket)
					r.Post("/tickets/{id}/knowledge", h.linkArticle)
					r.Delete("/tickets/{id}/knowledge/{article}", h.unlinkArticle)
					r.Get("/cmdb/cis", h.listCIs)
					r.Post("/cmdb/cis", h.saveCI)
					r.Get("/cmdb/cis/{id}", h.getCI)
					r.Put("/cmdb/cis/{id}", h.saveCI)
					r.Post("/cmdb/relations", h.addRelation)
					r.Delete("/cmdb/relations/{id}", h.deleteRelation)
					r.Get("/assets", h.listAssets)
					r.Post("/assets", h.saveAsset)
					r.Get("/assets/{id}", h.getAsset)
					r.Put("/assets/{id}", h.saveAsset)
					r.Post("/kb/articles", h.saveArticle)
					r.Put("/kb/articles/{id}", h.saveArticle)
					// Removing records is for administrators; the others retire or archive them.
					r.With(require(auth.RoleAdmin)).Delete("/cmdb/cis/{id}", h.deleteCI)
					r.With(require(auth.RoleAdmin)).Delete("/assets/{id}", h.deleteAsset)
					r.With(require(auth.RoleAdmin)).Delete("/kb/articles/{id}", h.deleteArticle)
				})
			})
			r.Route("/admin", func(r chi.Router) {
				r.Use(require(auth.RoleAdmin))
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
				r.Post("/people/{id}/invite", h.invitePerson)
				r.Get("/audit", h.audit)
				r.Get("/system", h.system)
				r.Get("/automations", h.listAutomations)
				r.Get("/automations/templates", h.automationTemplates)
				r.Post("/automations", h.saveAutomation)
				r.Put("/automations/{id}", h.saveAutomation)
				r.Delete("/automations/{id}", h.deleteAutomation)
				r.Get("/automations/{id}/runs", h.automationRuns)
				r.Get("/outbox", h.outbox)
				r.Get("/processes/{type}", h.getProcess)
				r.Put("/processes/{type}", h.saveProcess)
				r.Delete("/processes/{type}", h.resetProcess)
				r.Get("/organizations", h.listOrganizations)
				r.Post("/organizations", h.saveOrganization)
				r.Put("/organizations/{id}", h.saveOrganization)
				r.Delete("/organizations/{id}", h.deleteOrganization)
				r.Put("/tags", h.renameTag)
				r.Get("/responses", h.listResponses)
				r.Post("/responses", h.saveResponse)
				r.Put("/responses/{id}", h.saveResponse)
				r.Delete("/responses/{id}", h.deleteResponse)
				r.Get("/macros", h.listMacros)
				r.Post("/macros", h.saveMacro)
				r.Put("/macros/{id}", h.saveMacro)
				r.Delete("/macros/{id}", h.deleteMacro)
				r.Post("/checklist-templates", h.saveChecklistTemplate)
				r.Put("/checklist-templates/{id}", h.saveChecklistTemplate)
				r.Delete("/checklist-templates/{id}", h.deleteChecklistTemplate)
				r.Get("/custom-fields", h.listCustomFields)
				r.Post("/custom-fields", h.saveCustomField)
				r.Put("/custom-fields/{id}", h.saveCustomField)
				r.Delete("/custom-fields/{id}", h.deleteCustomField)
				r.Get("/sla-plans", h.listSLAPlans)
				r.Post("/sla-plans", h.saveSLAPlan)
				r.Put("/sla-plans/{id}", h.saveSLAPlan)
				r.Delete("/sla-plans/{id}", h.deleteSLAPlan)
				r.Get("/signatures", h.listSignatures)
				r.Post("/signatures", h.saveSignature)
				r.Put("/signatures/{id}", h.saveSignature)
				r.Delete("/signatures/{id}", h.deleteSignature)
				r.Get("/mailboxes", h.listMailboxes)
				r.Post("/mailboxes", h.saveMailbox)
				r.Put("/mailboxes/{id}", h.saveMailbox)
				r.Delete("/mailboxes/{id}", h.deleteMailbox)
				r.Post("/mailboxes/{id}/check", h.checkMailbox)
				r.Get("/mail-filters", h.listMailFilters)
				r.Post("/mail-filters", h.saveMailFilter)
				r.Put("/mail-filters/{id}", h.saveMailFilter)
				r.Delete("/mail-filters/{id}", h.deleteMailFilter)
				r.Get("/inbound", h.inboundLog)
				r.Get("/people/{id}/export", h.exportPerson)
				r.Post("/people/{id}/forget", h.forgetPerson)
				r.Delete("/people/{id}/2fa", h.resetTwoFactor)
				r.Get("/webhooks", h.listWebhooks)
				r.Post("/webhooks", h.saveWebhook)
				r.Put("/webhooks/{id}", h.saveWebhook)
				r.Delete("/webhooks/{id}", h.deleteWebhook)
				r.Post("/webhooks/{id}/test", h.testWebhook)
				r.Post("/webhooks/{id}/secret", h.rotateWebhook)
				r.Get("/webhooks/{id}/deliveries", h.webhookDeliveries)
				// Tokens are made by people only: a token cannot make another.
				r.With(h.people).Get("/api-tokens", h.listAPITokens)
				r.With(h.people).Post("/api-tokens", h.createAPIToken)
				r.With(h.people).Delete("/api-tokens/{id}", h.revokeAPIToken)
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
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; frame-src 'self' blob:; frame-ancestors 'none'")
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

type handlers struct{ o Options }

func (h *handlers) session(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	org := ""
	assistant, autoSuggest := true, false
	if h.o.Admin != nil {
		if s, err := h.o.Admin.Settings(r.Context(), p.TenantID); err == nil {
			org, assistant, autoSuggest = s.Organization, s.Assistant.Enabled, s.Assistant.SuggestOnNew
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":    true,
		"devMode":          p.Demo,
		"user":             map[string]string{"id": p.UserID, "name": p.Name, "email": p.Email, "role": p.Role},
		"organization":     org,
		"aiEnabled":        h.aiEnabled(r),
		"assistantEnabled": assistant,
		"suggestOnNew":     autoSuggest,
	})
}

// listTickets returns one page of the list: a view (quick filter), search
// terms, an order and an offset. Requesters only ever see their own tickets.
func (h *handlers) listTickets(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := ticket.Query{View: v.Get("view"), Type: v.Get("type"), Q: v.Get("q"), Sort: v.Get("sort"), Organization: v.Get("org"), Tag: v.Get("tag")}
	q.Limit, _ = strconv.Atoi(v.Get("limit"))
	q.Offset, _ = strconv.Atoi(v.Get("offset"))
	p := principal(r)
	q.Requesters = ownTickets(p)
	page, err := h.o.Tickets.Search(r.Context(), p.TenantID, q)
	if err != nil {
		fail(w, r, err)
		return
	}
	if q.Requesters != nil {
		for i := range page.Items {
			page.Items[i].Tags = []string{}
		}
	}
	writeJSON(w, http.StatusOK, page)
}

// ownTickets limits a requester to the tickets they opened; nil for agents.
func ownTickets(p auth.Principal) []string {
	if p.Can(auth.RoleAgent) {
		return nil
	}
	out := []string{}
	for _, who := range []string{p.Name, p.Email} {
		if who = strings.ToLower(strings.TrimSpace(who)); who != "" {
			out = append(out, who)
		}
	}
	return out
}

func (h *handlers) stats(w http.ResponseWriter, r *http.Request) {
	st, err := h.o.Tickets.Stats(r.Context(), tenantFrom(r), ownTickets(principal(r)))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *handlers) listViews(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	vs, err := h.o.Tickets.ListViews(r.Context(), p.TenantID, p.UserID, p.Can(auth.RoleAgent))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": vs})
}

func (h *handlers) saveView(w http.ResponseWriter, r *http.Request) {
	var in ticket.SavedView
	if !decode(w, r, &in) {
		return
	}
	p := principal(r)
	// Only the service desk shares views with the team.
	in.Shared = in.Shared && p.Can(auth.RoleAgent)
	v, err := h.o.Tickets.SaveView(r.Context(), p.TenantID, p.UserID, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (h *handlers) deleteView(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if err := h.o.Tickets.DeleteView(r.Context(), p.TenantID, p.UserID, chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) createTicket(w http.ResponseWriter, r *http.Request) {
	var in ticket.CreateInput
	if !decode(w, r, &in) {
		return
	}
	if p := principal(r); !p.Can(auth.RoleAgent) {
		// Requesters open incidents and service requests for themselves and
		// cannot assign them; problems and changes are opened by IT.
		in.Requester, in.Assignee, in.Organization, in.Tags = p.Name, "", "", nil
		if in.Type != "" && in.Type != ticket.TypeIncident && in.Type != ticket.TypeRequest && in.Type != "service_request" {
			writeError(w, http.StatusForbidden, "puoi aprire solo incident e service request")
			return
		}
	}
	t, err := h.o.Tickets.Create(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	h.syncCI(r, t)
	writeJSON(w, http.StatusCreated, t)
}

func (h *handlers) getTicket(w http.ResponseWriter, r *http.Request) {
	t, ok := h.visibleTicket(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, forRole(principal(r), t))
}

func (h *handlers) updateTicket(w http.ResponseWriter, r *http.Request) {
	var in ticket.UpdateInput
	if !decode(w, r, &in) {
		return
	}
	var t ticket.Ticket
	var err error
	if h.o.Automations != nil {
		// Stage moves go through the process: its decisions and actions run.
		t, err = h.o.Automations.Move(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	} else {
		t, err = h.o.Tickets.Update(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	h.syncCI(r, t)
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) workflows(w http.ResponseWriter, r *http.Request) {
	mode, wfs, err := h.o.Tickets.TenantWorkflows(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	// ?preview=swarming shows another model before the admin switches to it.
	if p := r.URL.Query().Get("preview"); ticket.ValidMode(p) && p != mode {
		mode = p
		if wfs, err = h.o.Tickets.ModeWorkflows(r.Context(), tenantFrom(r), p); err != nil {
			fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": mode, "items": wfs})
}

func (h *handlers) joinSwarm(w http.ResponseWriter, r *http.Request) {
	var in ticket.SwarmInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.JoinSwarm(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) leaveSwarm(w http.ResponseWriter, r *http.Request) {
	in := ticket.SwarmInput{Member: r.URL.Query().Get("member")}
	t, err := h.o.Tickets.LeaveSwarm(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) suggest(w http.ResponseWriter, r *http.Request) {
	if h.assistantOff(w, r) {
		return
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
	if _, ok := h.visibleTicket(w, r); !ok {
		return
	}
	t, err := h.o.Tickets.SubmitSurvey(r.Context(), tenantFrom(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, forRole(principal(r), t))
}

func (h *handlers) comment(w http.ResponseWriter, r *http.Request) {
	var in ticket.CommentInput
	if !decode(w, r, &in) {
		return
	}
	in.FromRequester = false
	if !principal(r).Can(auth.RoleAgent) {
		in.FromRequester = true
		if in.Kind == "note" {
			writeError(w, http.StatusForbidden, "le note interne sono riservate agli agenti")
			return
		}
		if _, ok := h.visibleTicket(w, r); !ok {
			return
		}
	}
	t, err := h.o.Tickets.AddComment(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, forRole(principal(r), t))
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

// visibleTicket loads the ticket in the URL; a requester sees only their own
// (anything else answers 404, so ids of other people's tickets are not confirmed).
func (h *handlers) visibleTicket(w http.ResponseWriter, r *http.Request) (ticket.Ticket, bool) {
	t, err := h.o.Tickets.Get(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err == nil && !principal(r).Can(auth.RoleAgent) && !owns(principal(r), t.Requester) {
		err = ticket.ErrNotFound
	}
	if err != nil {
		fail(w, r, err)
		return ticket.Ticket{}, false
	}
	return t, true
}

// forRole hides internal notes, tags and links to other people's tickets
// from requesters.
func forRole(p auth.Principal, t ticket.Ticket) ticket.Ticket {
	if p.Can(auth.RoleAgent) {
		return t
	}
	t.Links, t.Tags, t.Followers, t.Checklist = nil, []string{}, nil, nil
	if t.Comments == nil {
		return t
	}
	public := []ticket.Comment{}
	for _, c := range t.Comments {
		if c.Kind != "note" {
			public = append(public, c)
		}
	}
	t.Comments = public
	return t
}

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
	var uv auth.ValidationError
	var dv desk.ValidationError
	var iv inbound.ValidationError
	var wv webhook.ValidationError
	switch {
	case errors.As(err, &wv):
		writeError(w, http.StatusUnprocessableEntity, wv.Msg)
	case errors.Is(err, auth.ErrBadCode), errors.Is(err, auth.ErrNoTwoFactor):
		writeError(w, http.StatusUnprocessableEntity, err.Error())
	case errors.As(err, &dv):
		writeError(w, http.StatusUnprocessableEntity, dv.Msg)
	case errors.As(err, &iv):
		writeError(w, http.StatusUnprocessableEntity, iv.Msg)
	case errors.As(err, &uv):
		writeError(w, http.StatusUnprocessableEntity, uv.Msg)
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, ve.Msg)
	case errors.As(err, &ae):
		writeError(w, http.StatusUnprocessableEntity, ae.Msg)
	case errors.Is(err, ticket.ErrNotFound), errors.Is(err, admin.ErrNotFound), errors.Is(err, desk.ErrNotFound), errors.Is(err, inbound.ErrNotFound),
		errors.Is(err, webhook.ErrNotFound):
		writeError(w, http.StatusNotFound, "non trovato")
	case r.Context().Err() != nil:
		// The client went away (a page left before the answer): nothing to report.
		writeError(w, http.StatusServiceUnavailable, "richiesta interrotta")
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
