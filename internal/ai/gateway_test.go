package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHeuristic(t *testing.T) {
	s := Heuristic(TicketInput{Title: "VPN non funziona", Description: "Siamo tutti bloccati da stamattina. Urgente!"})
	if s.Category != "Rete e VPN" || s.Priority != 2 || s.Sentiment >= 0 {
		t.Fatalf("got %+v", s)
	}
	if !strings.Contains(s.Why, "vpn") {
		t.Errorf("why should explain the rule: %s", s.Why)
	}
}

func TestGatewayWithoutProviderUsesHeuristic(t *testing.T) {
	g := NewGateway(nil)
	s, meta, err := g.Suggest(context.Background(), TicketInput{Title: "Stampante", Description: "Il toner è finito."})
	if err != nil || !meta.Fallback || meta.Provider != "none" || s.Category != "Stampanti" {
		t.Fatalf("got %+v %+v %v", s, meta, err)
	}
}

// The provider must never receive personal data, and the answer must come
// back with the original values restored.
func TestGatewayRedactsForExternalProviders(t *testing.T) {
	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		received = body.Messages[1].Content
		answer := `{"summary":"L'utente [EMAIL_1] non accede alla VPN.","category":"rete e vpn","priority":2,"draft":"Gentile utente, la contattiamo a [EMAIL_1].","why":"VPN","sentiment":-0.4}`
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "```json\n" + answer + "\n```"}}}})
	}))
	defer srv.Close()

	p, err := NewProvider(Config{Provider: "mistral", BaseURL: srv.URL, APIKey: "k", Model: "m"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	s, meta, err := NewGateway(p).Suggest(context.Background(), TicketInput{
		Title: "VPN", Description: "Scrivetemi a anna.rossi@example.it", Requester: "Anna",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(received, "anna.rossi@example.it") {
		t.Fatalf("personal data sent to provider: %s", received)
	}
	if meta.Redactions != 1 || meta.Fallback {
		t.Fatalf("meta %+v", meta)
	}
	if s.Category != "Rete e VPN" || !strings.Contains(s.Draft, "anna.rossi@example.it") {
		t.Fatalf("suggestion %+v", s)
	}
}

func TestGatewayFallsBackOnProviderError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	p, _ := NewProvider(Config{Provider: "ollama", BaseURL: srv.URL, Model: "m"}, srv.Client())
	s, meta, err := NewGateway(p).Suggest(context.Background(), TicketInput{Title: "Password scaduta"})
	if err == nil || !meta.Fallback || s.Category != "Accessi e account" {
		t.Fatalf("got %+v %+v %v", s, meta, err)
	}
}

func TestAnthropicProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "k" || r.Header.Get("anthropic-version") == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"content": []any{map[string]string{"type": "text", "text": "ok"}}})
	}))
	defer srv.Close()
	p, err := NewProvider(Config{Provider: "anthropic", BaseURL: srv.URL, APIKey: "k", Model: "m"}, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.Complete(context.Background(), "s", "u")
	if err != nil || out != "ok" {
		t.Fatalf("got %q %v", out, err)
	}
}

func TestCatalogBuild(t *testing.T) {
	for _, p := range Catalog {
		base := ""
		if p.RequiresBaseURL {
			base = "https://llm.example.com"
		}
		pr, err := Build(p.ID, base, "sk-test-key-123456", p.Suggestions[0], nil)
		if err != nil {
			t.Fatalf("%s: %v", p.ID, err)
		}
		if pr.Name() != p.ID || pr.External() == p.SelfHosted {
			t.Fatalf("%s: name %s external %v", p.ID, pr.Name(), pr.External())
		}
	}
	if _, err := Build("openai", "", "", "gpt-4o", nil); err == nil {
		t.Fatal("hosted provider without key accepted")
	}
	if _, err := Build("ollama", "", "", "qwen2.5:7b", nil); err == nil {
		t.Fatal("ollama without base URL accepted")
	}
	if _, err := Build("openai", "", "k", "bad model; rm", nil); err == nil {
		t.Fatal("invalid model accepted")
	}
}

func TestValidateBaseURL(t *testing.T) {
	for _, u := range []string{"http://example.com", "https://user:pw@example.com", "ftp://x", "https://127.0.0.1/v1", "https://10.0.0.5", "https://localhost:11434"} {
		if _, err := ValidateBaseURL(u, false); err == nil {
			t.Errorf("%s accepted", u)
		}
	}
	if got, err := ValidateBaseURL("http://localhost:11434/", true); err != nil || got != "http://localhost:11434" {
		t.Fatalf("private allowed: %q %v", got, err)
	}
}

func TestExplain(t *testing.T) {
	if Explain(HTTPError{Status: 401}) != "chiave API non valida o senza permessi" || Explain(HTTPError{Status: 429}) == "" {
		t.Fatal("explain")
	}
}
