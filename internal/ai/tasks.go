package ai

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Tasks beyond the ticket suggestion: free instructions from a workflow,
// writing tools in the editor, and embeddings for similar tickets.

// ErrNoProvider means no AI provider is configured: the task has no local
// fallback.
var ErrNoProvider = errors.New("l'assistente AI non è configurato: collega un provider in Console admin → Assistente AI")

// Ask sends instructions and a text to the provider, masking personal data
// for external providers and restoring it in the answer.
func (g *Gateway) Ask(ctx context.Context, version, system, user string) (string, Meta, error) {
	meta := Meta{PromptVersion: version}
	if g.provider == nil {
		meta.Provider, meta.Model, meta.Fallback = "none", "none", true
		return "", meta, ErrNoProvider
	}
	start := time.Now()
	red := Redaction{Text: user}
	if g.provider.External() {
		red = g.redactor.Redact(user)
	}
	meta.Provider, meta.Model = g.provider.Name(), g.provider.Model()
	meta.RedactedInput, meta.Redactions = red.Text, red.Count()
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	raw, err := g.provider.Complete(ctx, system+"\nI valori tra parentesi quadre sono dati personali mascherati: lasciali invariati.", red.Text)
	meta.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		return "", meta, fmt.Errorf("il provider AI non ha risposto: %s", Explain(err))
	}
	return strings.TrimSpace(red.Restore(raw)), meta, nil
}

// Writing tools offered in the reply editor.
var Rewrites = map[string]string{
	"improve":  "Migliora il testo: più chiaro, cortese e professionale, stesso significato e stessa lingua.",
	"fix":      "Correggi solo ortografia, grammatica e punteggiatura. Non cambiare altro.",
	"shorter":  "Accorcia il testo mantenendo tutte le informazioni importanti.",
	"formal":   "Riscrivi con un tono più formale, adatto a un cliente.",
	"friendly": "Riscrivi con un tono più cordiale e vicino, sempre professionale.",
	"en":       "Traduci il testo in inglese.",
	"it":       "Traduci il testo in italiano.",
	"de":       "Traduci il testo in tedesco.",
	"fr":       "Traduci il testo in francese.",
	"es":       "Traduci il testo in spagnolo.",
}

// RewriteVersion identifies the prompt of the writing tools.
const RewriteVersion = "rewrite/2026-12-04"

// Rewrite applies a writing tool to a text of the editor.
func (g *Gateway) Rewrite(ctx context.Context, action, text string) (string, Meta, error) {
	how, ok := Rewrites[action]
	if !ok {
		return "", Meta{}, errors.New("strumento di scrittura sconosciuto")
	}
	system := "Sei l'assistente di scrittura di un service desk IT. " + how +
		" Rispondi SOLO con il testo finale, senza introduzioni, virgolette o spiegazioni."
	return g.Ask(ctx, RewriteVersion, system, text)
}

// Embedder turns texts into vectors for semantic search.
type Embedder interface {
	// Embed returns one vector per text and the model that made them.
	Embed(ctx context.Context, texts []string) ([][]float32, string, error)
}

// Embedder returns the embedding side of the provider, when it has one.
func (g *Gateway) Embedder() Embedder {
	if e, ok := g.provider.(Embedder); ok && e != nil {
		if oc, ok := g.provider.(*openAICompatible); ok && embeddingModel(oc.name) == "" {
			return nil
		}
		return e
	}
	return nil
}

// External reports whether the configured provider is a cloud service.
func (g *Gateway) External() bool { return g.provider != nil && g.provider.External() }

// embeddingModel is the embedding model of a provider of the catalog.
func embeddingModel(provider string) string {
	switch provider {
	case "openai", "openrouter":
		return "text-embedding-3-small"
	case "mistral":
		return "mistral-embed"
	case "ollama":
		return "nomic-embed-text"
	case "gemini":
		return "text-embedding-004"
	}
	return ""
}

func (p *openAICompatible) Embed(ctx context.Context, texts []string) ([][]float32, string, error) {
	model := embeddingModel(p.name)
	if model == "" {
		return nil, "", errors.New("questo provider non calcola embedding")
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	if err := postJSON(ctx, p.hc, p.baseURL+"/embeddings", headers, map[string]any{"model": model, "input": texts}, &out); err != nil {
		return nil, "", err
	}
	if len(out.Data) != len(texts) {
		return nil, "", errors.New("risposta degli embedding incompleta")
	}
	vecs := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(texts) {
			return nil, "", errors.New("risposta degli embedding non valida")
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, p.name + "/" + model, nil
}
