package webhook_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/webhook"
)

func TestDeliverySignedAndLogged(t *testing.T) {
	url := os.Getenv("ITSM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("ITSM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Open(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	tenant := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(ctx, pool, tenant, "hooks "+tenant[:8]); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var got []*http.Request
	var bodies [][]byte
	fail := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got, bodies = append(got, r), append(bodies, body)
		f := fail
		mu.Unlock()
		if f {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	box, _ := secret.New(strings.Repeat("w", 40))
	svc := &webhook.Service{Pool: pool, Secrets: box, AllowPrivate: true, Now: time.Now}
	if _, err := svc.Save(ctx, tenant, "admin", webhook.Hook{Name: "CRM", URL: "ftp://x", Events: []string{"created"}}); err == nil {
		t.Fatal("a non-http address was accepted")
	}
	h, err := svc.Save(ctx, tenant, "admin", webhook.Hook{Name: "CRM", URL: srv.URL + "/alveo", Events: []string{"created", "created"}, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h.Secret, "whsec_") || len(h.Events) != 1 {
		t.Fatalf("hook: %+v", h)
	}
	if list, _ := svc.Hooks(ctx, tenant); len(list) != 1 || list[0].Secret != "" {
		t.Fatalf("the secret is listed: %+v", list)
	}

	tk := ticket.Ticket{ID: "00000000-0000-4000-8000-000000000042", Key: "INC-42", Title: "Server giù"}
	svc.OnTicketEvent(ctx, tenant, ticket.Event{Kind: ticket.EventCreated, Ticket: tk, Actor: "Giulia"})
	svc.OnTicketEvent(ctx, tenant, ticket.Event{Kind: ticket.EventAssigned, Ticket: tk})
	if len(got) != 1 {
		t.Fatalf("deliveries: %d", len(got))
	}
	r := got[0]
	if r.Header.Get("X-Alveo-Event") != "created" || r.Header.Get("X-Alveo-Signature") != webhook.Sign(h.Secret, r.Header.Get("X-Alveo-Timestamp"), bodies[0]) {
		t.Fatalf("headers: %v", r.Header)
	}
	var p webhook.Payload
	if err := json.Unmarshal(bodies[0], &p); err != nil || p.Ticket == nil || p.Ticket.Key != "INC-42" || p.Actor != "Giulia" {
		t.Fatalf("payload: %s %v", bodies[0], err)
	}

	mu.Lock()
	fail = true
	mu.Unlock()
	d, err := svc.Test(ctx, tenant, h.ID)
	if err != nil || d.Status != 500 || d.Error == "" {
		t.Fatalf("test delivery: %+v %v", d, err)
	}
	log, _ := svc.Deliveries(ctx, tenant, h.ID)
	if len(log) != 2 || log[0].Event != "ping" {
		t.Fatalf("log: %+v", log)
	}
	list, _ := svc.Hooks(ctx, tenant)
	if list[0].LastStatus != 500 {
		t.Fatalf("last status: %+v", list[0])
	}

	// A new secret signs the next deliveries.
	rot, err := svc.Rotate(ctx, tenant, "admin", h.ID)
	if err != nil || rot.Secret == h.Secret {
		t.Fatalf("rotate: %v", err)
	}

	// Public addresses only, unless allowed.
	strict := &webhook.Service{Pool: pool, Secrets: box}
	if d, _ := strict.Test(ctx, tenant, h.ID); d.Status != 0 || !strings.Contains(d.Error, "pubblico") {
		t.Fatalf("a private address was called: %+v", d)
	}
	if err := svc.Delete(ctx, tenant, "admin", h.ID); err != nil {
		t.Fatal(err)
	}
}
