// Package webhook posts the ticket events to the addresses of the
// customer's own systems, signed with a secret only the two sides know.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrNotFound is returned when a webhook does not exist in the tenant.
var ErrNotFound = errors.New("webhook not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// ErrNoEncryption is returned when the server cannot keep the secrets.
var ErrNoEncryption = ValidationError{"per i webhook serve ITSM_ENCRYPTION_KEY sul server: il segreto di firma si salva cifrato"}

// Events a webhook can subscribe to: the ticket events.
var Events = []string{ticket.EventCreated, ticket.EventStageChanged, ticket.EventAssigned, ticket.EventCommented,
	ticket.EventSLAAtRisk, ticket.EventSLABreached}

// Hook is an address that receives the events.
type Hook struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	URL        string     `json:"url"`
	Events     []string   `json:"events"`
	Active     bool       `json:"active"`
	LastStatus int        `json:"lastStatus"`
	LastError  string     `json:"lastError"`
	LastAt     *time.Time `json:"lastAt,omitempty"`
	// Secret is shown once, when the hook is created or the secret renewed.
	Secret string `json:"secret,omitempty"`
}

// Delivery is one attempt to post an event.
type Delivery struct {
	ID         string    `json:"id"`
	Event      string    `json:"event"`
	TicketKey  string    `json:"ticketKey"`
	Status     int       `json:"status"`
	Error      string    `json:"error"`
	DurationMs int       `json:"durationMs"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Service keeps the webhooks and posts the events.
type Service struct {
	Pool    *pgxpool.Pool
	Secrets *secret.Box
	// AllowPrivate lets webhooks reach private addresses (self-hosted
	// systems on the same network). Off, only public addresses are called.
	AllowPrivate bool
	HTTP         *http.Client
	Now          func() time.Time
	// Async runs a delivery; nil delivers inline (tests).
	Async func(func())
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func publicIP(ip net.IP) bool {
	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast())
}

func (s *Service) client() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	d := &net.Dialer{Timeout: 10 * time.Second}
	if !s.AllowPrivate {
		// The check runs at connection time, so a DNS change cannot point a
		// webhook at the internal network.
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || !publicIP(ip) {
				return errors.New("l'indirizzo del webhook deve essere pubblico")
			}
			return nil
		}
	}
	s.HTTP = &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{DialContext: d.DialContext, Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 10 * time.Second},
		// A redirect could lead anywhere: the answer is taken as it is.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return s.HTTP
}

const cols = `id, name, url, events, active, last_status, last_error, last_at`

func scan(r pgx.CollectableRow) (Hook, error) {
	var h Hook
	err := r.Scan(&h.ID, &h.Name, &h.URL, &h.Events, &h.Active, &h.LastStatus, &h.LastError, &h.LastAt)
	return h, err
}

// Hooks lists the webhooks of the tenant.
func (s *Service) Hooks(ctx context.Context, tenantID string) ([]Hook, error) {
	out := []Hook{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+cols+` FROM webhooks ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scan)
		return err
	})
	return out, err
}

func newSecret() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return "whsec_" + hex.EncodeToString(b)
}

func (h *Hook) normalize() error {
	h.Name = strings.TrimSpace(h.Name)
	if n := utf8.RuneCountInString(h.Name); n < 1 || n > 80 {
		return ValidationError{"dai un nome al webhook (massimo 80 caratteri)"}
	}
	h.URL = strings.TrimSpace(h.URL)
	u, err := url.Parse(h.URL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || len(h.URL) > 500 {
		return ValidationError{"indirizzo non valido: usa https://…"}
	}
	seen := []string{}
	for _, e := range h.Events {
		if !slices.Contains(Events, e) {
			return ValidationError{fmt.Sprintf("evento sconosciuto: %q", e)}
		}
		if !slices.Contains(seen, e) {
			seen = append(seen, e)
		}
	}
	if len(seen) == 0 {
		return ValidationError{"scegli almeno un evento"}
	}
	h.Events = seen
	return nil
}

// Save creates or updates a webhook. A new one gets its secret, returned
// once.
func (s *Service) Save(ctx context.Context, tenantID, actor string, h Hook) (Hook, error) {
	if err := h.normalize(); err != nil {
		return Hook{}, err
	}
	if s.Secrets == nil {
		return Hook{}, ErrNoEncryption
	}
	var out Hook
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if h.ID == "" {
			plain := newSecret()
			var sealed string
			sealed, err = s.Secrets.Seal(plain, tenantID)
			if err != nil {
				return err
			}
			rows, err = tx.Query(ctx, `INSERT INTO webhooks (tenant_id, name, url, secret_enc, events, active) VALUES ($1, $2, $3, $4, $5, $6) RETURNING `+cols,
				tenantID, h.Name, h.URL, sealed, h.Events, h.Active)
			if err != nil {
				return err
			}
			out, err = pgx.CollectExactlyOneRow(rows, scan)
			out.Secret = plain
		} else {
			if _, err := uuidOK(h.ID); err != nil {
				return err
			}
			rows, err = tx.Query(ctx, `UPDATE webhooks SET name = $2, url = $3, events = $4, active = $5, updated_at = now() WHERE id = $1 RETURNING `+cols,
				h.ID, h.Name, h.URL, h.Events, h.Active)
			if err != nil {
				return err
			}
			out, err = pgx.CollectExactlyOneRow(rows, scan)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "webhook.saved", "webhook", out.ID, map[string]any{"name": out.Name, "url": out.URL, "events": out.Events})
	})
	return out, err
}

// Rotate gives the webhook a new secret, returned once.
func (s *Service) Rotate(ctx context.Context, tenantID, actor, id string) (Hook, error) {
	if s.Secrets == nil {
		return Hook{}, ErrNoEncryption
	}
	plain := newSecret()
	sealed, err := s.Secrets.Seal(plain, tenantID)
	if err != nil {
		return Hook{}, err
	}
	var out Hook
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE webhooks SET secret_enc = $2, updated_at = now() WHERE id::text = $1 RETURNING `+cols, id, sealed)
		if err != nil {
			return err
		}
		out, err = pgx.CollectExactlyOneRow(rows, scan)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "webhook.secret_renewed", "webhook", id, nil)
	})
	out.Secret = plain
	return out, err
}

// Delete removes a webhook and its deliveries.
func (s *Service) Delete(ctx context.Context, tenantID, actor, id string) error {
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM webhooks WHERE id::text = $1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return db.Audit(ctx, tx, tenantID, actor, "webhook.deleted", "webhook", id, nil)
	})
}

// Deliveries lists the last attempts of a webhook.
func (s *Service) Deliveries(ctx context.Context, tenantID, id string) ([]Delivery, error) {
	out := []Delivery{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, event, ticket_key, status, error, duration_ms, created_at FROM webhook_deliveries
			WHERE webhook_id::text = $1 ORDER BY created_at DESC LIMIT 50`, id)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Delivery, error) {
			var d Delivery
			err := r.Scan(&d.ID, &d.Event, &d.TicketKey, &d.Status, &d.Error, &d.DurationMs, &d.CreatedAt)
			return d, err
		})
		return err
	})
	return out, err
}

// Payload is the body posted to the webhook.
type Payload struct {
	ID         string          `json:"id"`
	Event      string          `json:"event"`
	OccurredAt time.Time       `json:"occurredAt"`
	Actor      string          `json:"actor,omitempty"`
	Ticket     *ticket.Ticket  `json:"ticket,omitempty"`
	Comment    *ticket.Comment `json:"comment,omitempty"`
	From       string          `json:"from,omitempty"`
}

type target struct {
	id, url, sealed string
}

// OnTicketEvent posts the event to every active webhook that asked for it.
func (s *Service) OnTicketEvent(ctx context.Context, tenantID string, ev ticket.Event) {
	var hooks []target
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, url, secret_enc FROM webhooks WHERE active AND $1 = ANY(events)`, ev.Kind)
		if err != nil {
			return err
		}
		hooks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
			var t target
			err := r.Scan(&t.id, &t.url, &t.sealed)
			return t, err
		})
		return err
	})
	if err != nil {
		slog.Error("webhooks: load", "err", err)
		return
	}
	if len(hooks) == 0 {
		return
	}
	tk := ev.Ticket
	p := Payload{Event: ev.Kind, OccurredAt: s.now().UTC(), Actor: ev.Actor, Ticket: &tk, Comment: ev.Comment, From: ev.From}
	for _, h := range hooks {
		h := h
		run := func() { s.deliver(context.WithoutCancel(ctx), tenantID, h, p) }
		if s.Async != nil {
			s.Async(run)
		} else {
			run()
		}
	}
}

// Test posts a "ping" event to the webhook and returns the delivery.
func (s *Service) Test(ctx context.Context, tenantID, id string) (Delivery, error) {
	var h target
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id, url, secret_enc FROM webhooks WHERE id::text = $1`, id).Scan(&h.id, &h.url, &h.sealed)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	})
	if err != nil {
		return Delivery{}, err
	}
	return s.deliver(ctx, tenantID, h, Payload{Event: "ping", OccurredAt: s.now().UTC()}), nil
}

// Sign returns the signature header of a body: the HMAC-SHA256 of
// "<timestamp>.<body>" with the webhook secret, in hex.
func Sign(secret, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) deliver(ctx context.Context, tenantID string, h target, p Payload) Delivery {
	d := Delivery{Event: p.Event, CreatedAt: s.now()}
	if p.Ticket != nil {
		d.TicketKey = p.Ticket.Key
	}
	start := time.Now()
	d.Status, d.Error = s.post(ctx, tenantID, h, &p)
	d.DurationMs = int(time.Since(start).Milliseconds())
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO webhook_deliveries (tenant_id, webhook_id, event, ticket_key, status, error, duration_ms)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, tenantID, h.id, d.Event, d.TicketKey, d.Status, d.Error, d.DurationMs).Scan(&d.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE webhooks SET last_status = $2, last_error = $3, last_at = now() WHERE id = $1`, h.id, d.Status, d.Error); err != nil {
			return err
		}
		// Only the last deliveries of each webhook are kept.
		_, err := tx.Exec(ctx, `DELETE FROM webhook_deliveries WHERE webhook_id = $1 AND id NOT IN
			(SELECT id FROM webhook_deliveries WHERE webhook_id = $1 ORDER BY created_at DESC LIMIT 200)`, h.id)
		return err
	})
	if err != nil {
		slog.Error("webhook delivery log", "webhook", h.id, "err", err)
	}
	return d
}

func (s *Service) post(ctx context.Context, tenantID string, h target, p *Payload) (int, string) {
	if s.Secrets == nil {
		return 0, "segreto di firma non leggibile: manca ITSM_ENCRYPTION_KEY"
	}
	plain, err := s.Secrets.Open(h.sealed, tenantID)
	if err != nil {
		return 0, "segreto di firma non leggibile: rigeneralo"
	}
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	p.ID = hex.EncodeToString(b)
	body, err := json.Marshal(p)
	if err != nil {
		return 0, err.Error()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(body))
	if err != nil {
		return 0, err.Error()
	}
	ts := strconv.FormatInt(p.OccurredAt.Unix(), 10)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Alveo-Webhook/1")
	req.Header.Set("X-Alveo-Event", p.Event)
	req.Header.Set("X-Alveo-Delivery", p.ID)
	req.Header.Set("X-Alveo-Timestamp", ts)
	req.Header.Set("X-Alveo-Signature", Sign(plain, ts, body))
	resp, err := s.client().Do(req)
	if err != nil {
		msg := err.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return 0, msg
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.StatusCode, fmt.Sprintf("risposta %d", resp.StatusCode)
	}
	return resp.StatusCode, ""
}

func uuidOK(id string) (string, error) {
	if len(id) != 36 || strings.Count(id, "-") != 4 {
		return "", ErrNotFound
	}
	return id, nil
}
