package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRewriteMasksAndRestores(t *testing.T) {
	var received string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []struct{ Content string } `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		received = body.Messages[1].Content
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "  Gentile cliente, scriva a [EMAIL_1].  "}}}})
	}))
	defer srv.Close()
	p, _ := NewProvider(Config{Provider: "mistral", BaseURL: srv.URL, APIKey: "k", Model: "m"}, srv.Client())
	out, meta, err := NewGateway(p).Rewrite(context.Background(), "formal", "ciao, scrivi a mario@example.it")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(received, "mario@example.it") || meta.Redactions != 1 {
		t.Fatalf("sent %q meta %+v", received, meta)
	}
	if out != "Gentile cliente, scriva a mario@example.it." {
		t.Fatalf("out = %q", out)
	}
	if _, _, err := NewGateway(p).Rewrite(context.Background(), "poem", "x"); err == nil {
		t.Fatal("unknown action accepted")
	}
	if _, _, err := NewGateway(nil).Ask(context.Background(), "v", "s", "u"); !errors.Is(err, ErrNoProvider) {
		t.Fatalf("no provider: %v", err)
	}
}

func TestEmbeddings(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			http.NotFound(w, r)
			return
		}
		var in struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.Model != "mistral-embed" || len(in.Input) != 2 {
			http.Error(w, "bad", 400)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{
			map[string]any{"index": 1, "embedding": []float32{0, 1}},
			map[string]any{"index": 0, "embedding": []float32{1, 0}},
		}})
	}))
	defer srv.Close()
	p, _ := NewProvider(Config{Provider: "mistral", BaseURL: srv.URL, APIKey: "k", Model: "m"}, srv.Client())
	e := NewGateway(p).Embedder()
	if e == nil {
		t.Fatal("mistral has embeddings")
	}
	v, model, err := e.Embed(context.Background(), []string{"a", "b"})
	if err != nil || model != "mistral/mistral-embed" || v[0][0] != 1 || v[1][1] != 1 {
		t.Fatalf("v=%v model=%s err=%v", v, model, err)
	}
	a, _ := NewProvider(Config{Provider: "anthropic", APIKey: "k", Model: "m"}, nil)
	if NewGateway(a).Embedder() != nil || NewGateway(nil).Embedder() != nil {
		t.Fatal("embedder where there is none")
	}
	g, _ := NewProvider(Config{Provider: "openai-compatible", BaseURL: srv.URL, Model: "m"}, nil)
	if g != nil && NewGateway(g).Embedder() != nil {
		t.Fatal("generic endpoint has no known embedding model")
	}
}
