package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/desk"
	"github.com/coobox-89/itsm-open-project/internal/inbound"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// The help desk tools: customer companies, files, tags, links, merging,
// canned responses, macros, signatures and the mailboxes read for tickets.

// listOrganizations and listTags answer requesters with an empty list: the
// lists are for the service desk, and a portal page that asks gets nothing.
func (h *handlers) listOrganizations(w http.ResponseWriter, r *http.Request) {
	if !principal(r).Can(auth.RoleAgent) {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	list, err := h.o.Admin.Organizations(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveOrganization(w http.ResponseWriter, r *http.Request) {
	var in admin.Organization
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	o, err := h.o.Admin.SaveOrganization(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], o)
}

func (h *handlers) deleteOrganization(w http.ResponseWriter, r *http.Request) {
	if err := h.o.Admin.DeleteOrganization(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listTags(w http.ResponseWriter, r *http.Request) {
	if !principal(r).Can(auth.RoleAgent) {
		writeJSON(w, http.StatusOK, map[string]any{"items": []any{}})
		return
	}
	list, err := h.o.Tickets.Tags(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) renameTag(w http.ResponseWriter, r *http.Request) {
	var in struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := h.o.Tickets.RenameTag(r.Context(), tenantFrom(r), actor(r), in.From, in.To)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"tickets": n})
}

func (h *handlers) addLink(w http.ResponseWriter, r *http.Request) {
	var in ticket.LinkInput
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.AddLink(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) removeLink(w http.ResponseWriter, r *http.Request) {
	t, err := h.o.Tickets.RemoveLink(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), chi.URLParam(r, "other"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) mergeTicket(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Into string `json:"into"`
	}
	if !decode(w, r, &in) {
		return
	}
	t, err := h.o.Tickets.Merge(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), in.Into)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

// uploadAttachment stores one file (multipart field "file"). With
// ?pending=true the file waits in the editor for the message it goes with.
func (h *handlers) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	if !principal(r).Can(auth.RoleAgent) {
		if _, ok := h.visibleTicket(w, r); !ok {
			return
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, ticket.MaxAttachment+(1<<20))
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("file troppo grande (massimo %d MB)", ticket.MaxAttachment>>20))
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "manca il file (campo \"file\")")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, ticket.MaxAttachment+1))
	if err != nil {
		fail(w, r, err)
		return
	}
	ct := hdr.Header.Get("Content-Type")
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	pending := r.URL.Query().Get("pending") == "true"
	a, err := h.o.Tickets.Upload(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id"), pending, ticket.File{Name: hdr.Filename, ContentType: ct, Data: data})
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, a)
}

// inlineTypes are shown in the page; everything else downloads.
var inlineTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true, "application/pdf": true}

// downloadAttachment returns a file. Requesters reach only the files of
// their own tickets, never the ones of internal notes or of others' drafts.
func (h *handlers) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	a, data, ticketID, kind, err := h.o.Tickets.Download(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if err == nil {
		p := principal(r)
		if a.Pending && !strings.EqualFold(a.UploadedBy, p.Name) {
			err = ticket.ErrNotFound
		} else if !p.Can(auth.RoleAgent) {
			if kind == "note" {
				err = ticket.ErrNotFound
			} else if t, gerr := h.o.Tickets.Get(r.Context(), tenantFrom(r), ticketID); gerr != nil || !owns(p, t.Requester) {
				err = ticket.ErrNotFound
			}
		}
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	disp := "attachment"
	if inlineTypes[a.ContentType] {
		disp = "inline"
	}
	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": a.Name}))
	if mime.FormatMediaType(disp, map[string]string{"filename": a.Name}) == "" {
		w.Header().Set("Content-Disposition", disp+"; filename*=UTF-8''"+url.PathEscape(a.Name))
	}
	// A file can never run as a page of the app.
	w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	_, _ = w.Write(data)
}

func (h *handlers) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p := principal(r)
	a, _, _, _, err := h.o.Tickets.Download(r.Context(), tenantFrom(r), id)
	if err == nil && !p.Can(auth.RoleAgent) && !strings.EqualFold(a.UploadedBy, p.Name) {
		err = ticket.ErrNotFound
	}
	if err == nil {
		err = h.o.Tickets.DeleteAttachment(r.Context(), tenantFrom(r), actor(r), id)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) deskOff(w http.ResponseWriter) bool {
	if h.o.Desk == nil {
		writeError(w, http.StatusServiceUnavailable, "strumenti del service desk non configurati")
		return true
	}
	return false
}

func (h *handlers) listResponses(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	list, err := h.o.Desk.Responses(r.Context(), tenantFrom(r), !strings.HasPrefix(r.URL.Path, "/api/v1/admin/"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveResponse(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	var in desk.Response
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	x, err := h.o.Desk.SaveResponse(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], x)
}

func (h *handlers) deleteResponse(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	if err := h.o.Desk.DeleteResponse(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) listMacros(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	list, err := h.o.Desk.Macros(r.Context(), tenantFrom(r), !strings.HasPrefix(r.URL.Path, "/api/v1/admin/"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveMacro(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	var in desk.Macro
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	x, err := h.o.Desk.SaveMacro(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], x)
}

func (h *handlers) deleteMacro(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	if err := h.o.Desk.DeleteMacro(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) applyMacro(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	t, err := h.o.Desk.ApplyMacro(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "macro"), chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *handlers) listSignatures(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	list, err := h.o.Desk.Signatures(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveSignature(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	var in desk.Signature
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	x, err := h.o.Desk.SaveSignature(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], x)
}

func (h *handlers) deleteSignature(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	if err := h.o.Desk.DeleteSignature(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// mySignature returns the signature that closes the replies of the person.
func (h *handlers) mySignature(w http.ResponseWriter, r *http.Request) {
	if h.deskOff(w) {
		return
	}
	p := principal(r)
	body, err := h.o.Desk.SignatureFor(r.Context(), p.TenantID, p.Name, p.Email)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"body": body})
}

func (h *handlers) inboundOff(w http.ResponseWriter) bool {
	if h.o.Inbound == nil {
		writeError(w, http.StatusServiceUnavailable, "posta in arrivo non configurata")
		return true
	}
	return false
}

func (h *handlers) listMailboxes(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	list, err := h.o.Inbound.Mailboxes(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "encryption": h.o.Inbound.Secrets != nil})
}

func (h *handlers) saveMailbox(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	var in inbound.Mailbox
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	mb, err := h.o.Inbound.SaveMailbox(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], mb)
}

func (h *handlers) deleteMailbox(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	if err := h.o.Inbound.DeleteMailbox(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// checkMailbox reads a mailbox now: the console's "Verifica e leggi".
func (h *handlers) checkMailbox(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	n, err := h.o.Inbound.Check(r.Context(), tenantFrom(r), chi.URLParam(r, "id"))
	if errors.Is(err, inbound.ErrNotFound) {
		fail(w, r, err)
		return
	}
	res := map[string]any{"ok": err == nil, "imported": n, "message": ""}
	if err != nil {
		res["message"] = err.Error()
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *handlers) listMailFilters(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	list, err := h.o.Inbound.Filters(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}

func (h *handlers) saveMailFilter(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	var in inbound.Filter
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	f, err := h.o.Inbound.SaveFilter(r.Context(), tenantFrom(r), actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, map[bool]int{true: http.StatusCreated, false: http.StatusOK}[in.ID == ""], f)
}

func (h *handlers) deleteMailFilter(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	if err := h.o.Inbound.DeleteFilter(r.Context(), tenantFrom(r), actor(r), chi.URLParam(r, "id")); err != nil {
		fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) inboundLog(w http.ResponseWriter, r *http.Request) {
	if h.inboundOff(w) {
		return
	}
	list, err := h.o.Inbound.Log(r.Context(), tenantFrom(r), 80)
	if err != nil {
		fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list})
}
