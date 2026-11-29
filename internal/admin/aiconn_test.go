package admin_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
)

func setup(t *testing.T) (*pgxpool.Pool, *admin.Service) {
	t.Helper()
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
	box, err := secret.New(strings.Repeat("t", 40))
	if err != nil {
		t.Fatal(err)
	}
	return pool, &admin.Service{Pool: pool, Secrets: box, AllowPrivateAI: true}
}

func newTenant(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	id := fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
	if err := db.CreateTenant(context.Background(), pool, id, "test "+id[:8]); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestAIConnectionKeyStaysSecret(t *testing.T) {
	pool, svc := setup(t)
	ctx := context.Background()
	a, b := newTenant(t, pool), newTenant(t, pool)

	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{"message": map[string]string{"content": "OK"}}}})
	}))
	defer srv.Close()

	const key = "sk-segreta-1234567890abcd"
	c, err := svc.SaveAIConnection(ctx, a, "admin", "", admin.AIConnectionInput{Provider: "openai_compatible", APIKey: key, BaseURL: srv.URL + "/v1", Model: "qwen2.5:7b", Active: true})
	if err != nil {
		t.Fatal(err)
	}
	if c.KeyHint != "…abcd" || !c.HasKey || !c.Active {
		t.Fatalf("connection = %+v", c)
	}
	out, _ := json.Marshal(c)
	if strings.Contains(string(out), "segreta") {
		t.Fatal("API response contains the key")
	}

	// Stored only encrypted, and never in the audit log.
	var stored string
	var leaks int
	if err := pool.QueryRow(ctx, `SELECT api_key_enc FROM ai_connections WHERE id = $1`, c.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "segreta") {
		t.Fatal("key stored in clear")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE data::text LIKE '%segreta%'`).Scan(&leaks); err != nil {
		t.Fatal(err)
	}
	if leaks != 0 {
		t.Fatal("key written to the audit log")
	}

	// The test call reaches the provider with the decrypted key.
	res, err := svc.TestAIConnection(ctx, a, c.ID)
	if err != nil || !res.OK || gotAuth != "Bearer "+key {
		t.Fatalf("test = %+v err=%v auth=%q", res, err, gotAuth)
	}

	// Editing without a new key keeps the stored one.
	c2, err := svc.SaveAIConnection(ctx, a, "admin", c.ID, admin.AIConnectionInput{Provider: "openai_compatible", Label: "Server interno", BaseURL: srv.URL + "/v1", Model: "llama3.1:8b", Active: true})
	if err != nil || !c2.HasKey || c2.KeyHint != "…abcd" || c2.Label != "Server interno" {
		t.Fatalf("update = %+v err=%v", c2, err)
	}
	p, err := svc.ActiveAIProvider(ctx, a)
	if err != nil || p == nil || p.Model() != "llama3.1:8b" {
		t.Fatalf("active provider = %v err=%v", p, err)
	}

	// Another tenant sees nothing and has no provider.
	if cs, _ := svc.AIConnections(ctx, b); len(cs) != 0 {
		t.Fatalf("tenant B sees %d connections", len(cs))
	}
	if p, _ := svc.ActiveAIProvider(ctx, b); p != nil {
		t.Fatal("tenant B got tenant A provider")
	}
	if _, err := svc.TestAIConnection(ctx, b, c.ID); err == nil {
		t.Fatal("tenant B tested tenant A connection")
	}

	// Hosted providers need a key; deactivating falls back to none.
	if _, err := svc.SaveAIConnection(ctx, a, "admin", "", admin.AIConnectionInput{Provider: "anthropic", Model: "claude-sonnet-4-5"}); err == nil {
		t.Fatal("anthropic without key accepted")
	}
	if err := svc.ActivateAIConnection(ctx, a, "admin", ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := svc.ActiveAIProvider(ctx, a); p != nil {
		t.Fatal("provider still active")
	}
	if err := svc.DeleteAIConnection(ctx, a, "admin", c.ID); err != nil {
		t.Fatal(err)
	}
}

func TestAIConnectionWithoutEncryptionKey(t *testing.T) {
	pool, svc := setup(t)
	svc.Secrets = nil
	a := newTenant(t, pool)
	_, err := svc.SaveAIConnection(context.Background(), a, "admin", "", admin.AIConnectionInput{Provider: "openai", APIKey: "sk-abcdefgh", Model: "gpt-4o-mini"})
	if err == nil || !strings.Contains(err.Error(), "ITSM_ENCRYPTION_KEY") {
		t.Fatalf("err = %v", err)
	}
}
