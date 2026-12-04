package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/auth"
)

// listPeople returns the directory; administrators also see who can sign in.
func (h *handlers) listPeople(w http.ResponseWriter, r *http.Request) {
	ps, err := h.o.Admin.People(r.Context(), tenantFrom(r))
	if err != nil {
		fail(w, r, err)
		return
	}
	if principal(r).Can(auth.RoleAdmin) && h.o.Auth != nil {
		ms, err := h.o.Auth.Members(r.Context(), tenantFrom(r))
		if err != nil {
			fail(w, r, err)
			return
		}
		for i := range ps {
			switch m, ok := ms[strings.ToLower(ps[i].Email)]; {
			case !ps[i].Active:
				ps[i].Access = "none"
			case ok:
				ps[i].Access, ps[i].LastLoginAt, ps[i].TwoFactor = m.Access, m.LastLoginAt, m.TwoFactor
			default:
				// In the directory but never invited: the invite creates the access.
				ps[i].Access = "invited"
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": ps})
}

// savePerson saves a person of the directory and applies it to the access
// of the workspace: role, address and deactivation take effect at once.
func (h *handlers) savePerson(w http.ResponseWriter, r *http.Request) {
	var in admin.Person
	if !decode(w, r, &in) {
		return
	}
	in.ID = chi.URLParam(r, "id")
	tenant := tenantFrom(r)
	oldEmail := ""
	if in.ID != "" {
		old, err := h.o.Admin.Person(r.Context(), tenant, in.ID)
		if err != nil {
			fail(w, r, err)
			return
		}
		oldEmail = old.Email
	}
	if h.o.Auth != nil {
		role := in.Role
		if role == "" {
			role = auth.RoleAgent
		}
		if err := h.o.Auth.CheckMemberChange(r.Context(), tenant, oldEmail, in.Email, role, in.Active); err != nil {
			fail(w, r, err)
			return
		}
	}
	p, err := h.o.Admin.SavePerson(r.Context(), tenant, actor(r), in)
	if err != nil {
		fail(w, r, err)
		return
	}
	p.Access = "none"
	if h.o.Auth != nil {
		m, err := h.o.Auth.SyncMember(r.Context(), tenant, oldEmail, p.Email, p.Name, p.Role, p.Active)
		if err != nil {
			fail(w, r, err)
			return
		}
		p.Access, p.LastLoginAt = m.Access, m.LastLoginAt
	}
	code := http.StatusOK
	if chi.URLParam(r, "id") == "" {
		code = http.StatusCreated
	}
	writeJSON(w, code, p)
}

// invitePerson emails a person a link to set their password and enter the
// workspace. The link is also returned, so the admin can hand it over when
// no mail server is configured.
func (h *handlers) invitePerson(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	tenant := tenantFrom(r)
	p, err := h.o.Admin.Person(r.Context(), tenant, chi.URLParam(r, "id"))
	if err != nil {
		fail(w, r, err)
		return
	}
	if !p.Active {
		writeError(w, http.StatusUnprocessableEntity, "la persona è disattivata: riattivala prima di invitarla")
		return
	}
	// Make sure the account and the access exist before the link.
	if _, err := h.o.Auth.SyncMember(r.Context(), tenant, "", p.Email, p.Name, p.Role, true); err != nil {
		fail(w, r, err)
		return
	}
	secret, _, err := h.o.Auth.PasswordLink(r.Context(), p.Email, auth.PurposeInvite)
	if err != nil || secret == "" {
		fail(w, r, fmt.Errorf("invite link: %w", err))
		return
	}
	link := h.publicURL(r) + "/#/password/" + secret
	org := ""
	if st, err := h.o.Admin.Settings(r.Context(), tenant); err == nil {
		org = st.Organization
	}
	inviter := principal(r).Name
	body := fmt.Sprintf("Buongiorno %s,\n\n%s ti ha dato accesso ad Alveo%s come %s.\n\nPer entrare scegli la tua password da questo link (vale 7 giorni):\n%s\n\nSe la tua organizzazione usa Google, Microsoft o GitHub puoi anche entrare con quei pulsanti, usando l'indirizzo %s.\n",
		p.Name, inviter, map[bool]string{true: " per " + org, false: ""}[org != ""], roleWord[p.Role], link, p.Email)
	status := "non inviata: posta in uscita non disponibile"
	if h.o.Automations != nil {
		if status, err = h.o.Automations.SendEmail(r.Context(), tenant, "", p.Email, "Il tuo accesso ad Alveo", body); err != nil {
			slog.Warn("invite email", "err", err)
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"link": link, "email": p.Email, "delivery": status})
}

var roleWord = map[string]string{auth.RoleAdmin: "amministratore", auth.RoleAgent: "agente", auth.RoleRequester: "richiedente"}

func (h *handlers) publicURL(r *http.Request) string {
	if h.o.Auth != nil && h.o.Auth.PublicURL != "" {
		return strings.TrimRight(h.o.Auth.PublicURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// forgotPassword emails a reset link when the address has an account. The
// answer is the same either way, so addresses cannot be discovered.
func (h *handlers) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	done := map[string]string{"status": "Se l'indirizzo ha un account, riceverai a breve un'email con il link per scegliere una nuova password."}
	secret, name, err := h.o.Auth.PasswordLink(r.Context(), in.Email, auth.PurposeReset)
	if err != nil {
		slog.Error("password reset", "err", err)
	}
	if secret == "" {
		writeJSON(w, http.StatusAccepted, done)
		return
	}
	link := h.publicURL(r) + "/#/password/" + secret
	body := fmt.Sprintf("Buongiorno %s,\n\nqualcuno ha chiesto di reimpostare la password del tuo account Alveo.\n\nPer sceglierne una nuova apri questo link entro un'ora:\n%s\n\nSe non sei stato tu, ignora questa email: la password attuale resta valida.\n", name, link)
	if h.o.Automations == nil || h.o.Automations.Mailer == nil {
		// Without a mail server the link cannot reach the person: never show it here.
		slog.Warn("password reset requested but no email delivery is configured (ITSM_MAIL_API_KEY or ITSM_SMTP_HOST)")
	} else {
		to := strings.ToLower(strings.TrimSpace(in.Email))
		go func() {
			if err := h.o.Automations.Mailer.Send(to, "Reimposta la password di Alveo", body); err != nil {
				slog.Warn("password reset email", "err", err)
			}
		}()
	}
	writeJSON(w, http.StatusAccepted, done)
}

func (h *handlers) passwordLink(w http.ResponseWriter, r *http.Request) {
	if !h.withAuth(w) {
		return
	}
	li, err := h.o.Auth.PasswordLinkInfo(r.Context(), chi.URLParam(r, "token"))
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, li)
}

func (h *handlers) setPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !h.withAuth(w) || !decode(w, r, &in) {
		return
	}
	s, err := h.o.Auth.SetPassword(r.Context(), chi.URLParam(r, "token"), in.Password)
	if err != nil {
		h.authFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}
