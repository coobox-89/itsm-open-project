package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// Config selects the installation-wide provider from environment variables.
// Each tenant can override it with its own connection from the admin console.
type Config struct {
	Provider string // none or a catalog id (openai, anthropic, gemini, mistral, ollama, openai-compatible, ...)
	BaseURL  string
	APIKey   string
	Model    string
}

// NewProvider returns nil for "none" or an empty provider.
func NewProvider(c Config, hc *http.Client) (Provider, error) {
	switch strings.ToLower(c.Provider) {
	case "", "none":
		return nil, nil
	}
	return Build(c.Provider, c.BaseURL, c.APIKey, c.Model, hc)
}

// openAICompatible covers OpenAI, Mistral, Ollama, vLLM and any server that
// implements the /chat/completions API.
type openAICompatible struct {
	name, baseURL, apiKey, model string
	external                     bool
	hc                           *http.Client
}

func (p *openAICompatible) Name() string   { return p.name }
func (p *openAICompatible) Model() string  { return p.model }
func (p *openAICompatible) External() bool { return p.external }

func (p *openAICompatible) Complete(ctx context.Context, system, user string) (string, error) {
	body := map[string]any{
		"model":       p.model,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	headers := map[string]string{}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	if err := postJSON(ctx, p.hc, p.baseURL+"/chat/completions", headers, body, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", errors.New("empty completion")
	}
	return out.Choices[0].Message.Content, nil
}

// anthropic implements the Messages API.
type anthropic struct {
	baseURL, apiKey, model string
	hc                     *http.Client
}

func (p *anthropic) Name() string   { return "anthropic" }
func (p *anthropic) Model() string  { return p.model }
func (p *anthropic) External() bool { return true }

func (p *anthropic) Complete(ctx context.Context, system, user string) (string, error) {
	body := map[string]any{
		"model":      p.model,
		"max_tokens": 1024,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": user}},
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	headers := map[string]string{"x-api-key": p.apiKey, "anthropic-version": "2023-06-01"}
	if err := postJSON(ctx, p.hc, strings.TrimRight(p.baseURL, "/")+"/v1/messages", headers, body, &out); err != nil {
		return "", err
	}
	var b strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			b.WriteString(c.Text)
		}
	}
	if b.Len() == 0 {
		return "", errors.New("empty completion")
	}
	return b.String(), nil
}

func postJSON(ctx context.Context, hc *http.Client, url string, headers map[string]string, in, out any) error {
	buf, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(buf))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		// Do not echo the response body: it can contain the prompt.
		return HTTPError{Status: resp.StatusCode}
	}
	return json.Unmarshal(data, out)
}
