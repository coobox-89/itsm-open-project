// Package ai is the single entry point for every AI feature. No other package
// talks to a model provider directly: redaction, logging, prompt versions and
// the "no AI" fallback all live here.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PromptVersion identifies the prompt used, so every logged decision can be
// traced back to the exact instructions the model received.
const PromptVersion = "ticket-suggest/2026-11-28"

// TicketInput is what the gateway knows about a ticket.
type TicketInput struct {
	Title       string
	Description string
	Requester   string
	Categories  []string
}

// Suggestion is the assistant output for one ticket. It is always a proposal:
// nothing is applied until a person accepts it.
type Suggestion struct {
	Summary   string  `json:"summary"`
	Category  string  `json:"category"`
	Priority  int     `json:"priority"`
	Draft     string  `json:"draft"`
	Why       string  `json:"why"`
	Sentiment float64 `json:"sentiment"`
}

// Meta describes how a suggestion was produced, for the AI decision log.
type Meta struct {
	Provider      string `json:"provider"`
	Model         string `json:"model"`
	PromptVersion string `json:"promptVersion"`
	RedactedInput string `json:"-"`
	Redactions    int    `json:"redactions"`
	LatencyMS     int64  `json:"latencyMs"`
	Fallback      bool   `json:"fallback"`
}

// Provider is a chat-completion backend.
type Provider interface {
	Name() string
	Model() string
	// External reports whether data leaves the installation (true for cloud APIs).
	External() bool
	Complete(ctx context.Context, system, user string) (string, error)
}

// Gateway routes AI requests to the configured provider.
type Gateway struct {
	provider Provider // nil means "no AI configured"
	redactor *Redactor
}

// NewGateway builds a gateway; provider may be nil.
func NewGateway(p Provider) *Gateway {
	return &Gateway{provider: p, redactor: NewRedactor()}
}

// Enabled reports whether a model provider is configured.
func (g *Gateway) Enabled() bool { return g.provider != nil }

// DefaultCategories are used when a tenant has not configured its own.
var DefaultCategories = []string{"Rete e VPN", "Postazioni di lavoro", "Email e collaborazione", "Applicazioni", "Accessi e account", "Stampanti", "Altro"}

const systemPrompt = `Sei l'assistente di un service desk IT italiano.
Ricevi un ticket e rispondi SOLO con un oggetto JSON con queste chiavi:
"summary" (max 2 frasi), "category" (una delle categorie date), "priority" (intero 1-4, 1 = critico),
"draft" (bozza di risposta cortese in italiano, firmata "Il service desk"),
"why" (una riga che spiega categoria e priorità), "sentiment" (numero da -1 a 1 sul tono del richiedente).
Non inventare fatti che non sono nel ticket. I valori tra parentesi quadre sono dati personali mascherati: lasciali invariati.`

// Suggest produces an assistant suggestion for a ticket. When no provider is
// configured, or the provider fails, it falls back to local heuristics so the
// product keeps working without AI.
func (g *Gateway) Suggest(ctx context.Context, in TicketInput) (Suggestion, Meta, error) {
	if len(in.Categories) == 0 {
		in.Categories = DefaultCategories
	}
	start := time.Now()
	meta := Meta{PromptVersion: PromptVersion}

	if g.provider == nil {
		s := Heuristic(in)
		meta.Provider, meta.Model, meta.Fallback = "none", "heuristic", true
		meta.LatencyMS = time.Since(start).Milliseconds()
		return s, meta, nil
	}

	user := fmt.Sprintf("Categorie: %s\nRichiedente: %s\nOggetto: %s\nDescrizione:\n%s",
		strings.Join(in.Categories, ", "), in.Requester, in.Title, in.Description)
	red := Redaction{Text: user}
	if g.provider.External() {
		red = g.redactor.Redact(user)
	}
	meta.Provider, meta.Model = g.provider.Name(), g.provider.Model()
	meta.RedactedInput, meta.Redactions = red.Text, red.Count()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, err := g.provider.Complete(ctx, systemPrompt, red.Text)
	meta.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		s := Heuristic(in)
		meta.Fallback = true
		return s, meta, fmt.Errorf("provider %s failed, used heuristic fallback: %w", meta.Provider, err)
	}
	s, err := parseSuggestion(red.Restore(raw))
	if err != nil {
		meta.Fallback = true
		return Heuristic(in), meta, err
	}
	s.Category = matchCategory(s.Category, in.Categories)
	if s.Priority < 1 || s.Priority > 4 {
		s.Priority = 3
	}
	return s, meta, nil
}

func parseSuggestion(raw string) (Suggestion, error) {
	// Models sometimes wrap JSON in prose or code fences: take the outermost object.
	i, j := strings.Index(raw, "{"), strings.LastIndex(raw, "}")
	if i < 0 || j <= i {
		return Suggestion{}, errors.New("model answer contains no JSON object")
	}
	var s Suggestion
	if err := json.Unmarshal([]byte(raw[i:j+1]), &s); err != nil {
		return Suggestion{}, fmt.Errorf("decode model answer: %w", err)
	}
	return s, nil
}

func matchCategory(got string, allowed []string) string {
	for _, c := range allowed {
		if strings.EqualFold(strings.TrimSpace(got), c) {
			return c
		}
	}
	return "Altro"
}
