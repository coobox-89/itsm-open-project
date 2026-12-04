package mail

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
)

// API sends email through the HTTPS API of a provider, for hosts that block
// the SMTP ports (Render free web services, for one).
type API struct {
	Provider, Key, From string
	// Endpoint overrides the provider URL (tests).
	Endpoint string
	Client   *http.Client
}

var endpoints = map[string]string{
	"brevo":  "https://api.brevo.com/v3/smtp/email",
	"resend": "https://api.resend.com/emails",
}

// APIFromEnv reads ITSM_MAIL_API (brevo or resend), ITSM_MAIL_API_KEY and
// ITSM_MAIL_FROM ("Alveo <noreply@example.com>" or a bare address). It
// returns nil when no key is set.
func APIFromEnv() (*API, error) {
	key := strings.TrimSpace(os.Getenv("ITSM_MAIL_API_KEY"))
	if key == "" {
		return nil, nil
	}
	p := strings.ToLower(strings.TrimSpace(os.Getenv("ITSM_MAIL_API")))
	if p == "" {
		p = "brevo"
	}
	if _, ok := endpoints[p]; !ok {
		return nil, fmt.Errorf("ITSM_MAIL_API %q non supportato: usa brevo o resend", p)
	}
	from := strings.TrimSpace(os.Getenv("ITSM_MAIL_FROM"))
	if _, err := mail.ParseAddress(from); err != nil {
		return nil, fmt.Errorf("ITSM_MAIL_FROM non valido: %w", err)
	}
	return &API{Provider: p, Key: key, From: from}, nil
}

// Send delivers the message.
func (a *API) Send(to, subject, body string) error {
	if a == nil {
		return errors.New("nessun servizio email configurato")
	}
	if strings.ContainsAny(to, "\r\n") || strings.ContainsAny(subject, "\r\n") {
		return errors.New("indirizzo o oggetto non validi")
	}
	from, err := mail.ParseAddress(a.From)
	if err != nil {
		return err
	}
	var payload any
	switch a.Provider {
	case "resend":
		payload = map[string]any{"from": from.String(), "to": []string{to}, "subject": subject, "text": body}
	default:
		sender := map[string]string{"email": from.Address}
		if from.Name != "" {
			sender["name"] = from.Name
		}
		payload = map[string]any{"sender": sender, "to": []map[string]string{{"email": to}}, "subject": subject, "textContent": body}
	}
	buf, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	url := a.Endpoint
	if url == "" {
		url = endpoints[a.Provider]
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if a.Provider == "resend" {
		req.Header.Set("Authorization", "Bearer "+a.Key)
	} else {
		req.Header.Set("api-key", a.Key)
	}
	c := a.Client
	if c == nil {
		c = &http.Client{Timeout: 20 * time.Second}
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return fmt.Errorf("%s: HTTP %d: %s", a.Provider, res.StatusCode, strings.TrimSpace(string(msg)))
	}
	return nil
}
