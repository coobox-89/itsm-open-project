package ai

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// ProviderInfo describes a provider a tenant can connect with its own key.
// Model names are free text: the catalog only gives non-binding suggestions.
type ProviderInfo struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Short           string   `json:"short"`
	Tint            string   `json:"tint"`
	Tag             string   `json:"tag"`
	Blurb           string   `json:"blurb"`
	Cost            string   `json:"cost"`
	KeyURL          string   `json:"keyUrl"`
	Site            string   `json:"site"`
	KeyPrefix       string   `json:"keyPrefix"`
	Steps           []string `json:"steps"`
	Suggestions     []string `json:"suggestions"`
	RequiresKey     bool     `json:"requiresKey"`
	RequiresBaseURL bool     `json:"requiresBaseUrl"`
	SelfHosted      bool     `json:"selfHosted"`

	kind    string // openai (chat/completions) or anthropic (messages)
	baseURL string // default endpoint for hosted providers
}

// Catalog lists every supported provider, hosted first.
var Catalog = []ProviderInfo{
	{ID: "openai", Label: "OpenAI", Short: "OA", Tint: "#10A37F", Tag: "A consumo", kind: "openai", baseURL: "https://api.openai.com/v1",
		Blurb: "I modelli GPT di OpenAI.", Cost: "A consumo: carica prima un piccolo credito in Billing.",
		KeyURL: "https://platform.openai.com/api-keys", Site: "platform.openai.com", KeyPrefix: "sk-", RequiresKey: true,
		Steps:       []string{"Accedi a platform.openai.com", "Apri API keys e scegli Create new secret key", "Copia la chiave: viene mostrata una sola volta"},
		Suggestions: []string{"gpt-4o-mini", "gpt-4o", "gpt-4.1", "o4-mini"}},
	{ID: "anthropic", Label: "Anthropic", Short: "AN", Tint: "#D4A27F", Tag: "A consumo", kind: "anthropic", baseURL: "https://api.anthropic.com",
		Blurb: "I modelli Claude di Anthropic.", Cost: "A consumo: aggiungi credito in Billing.",
		KeyURL: "https://console.anthropic.com/settings/keys", Site: "console.anthropic.com", KeyPrefix: "sk-ant-", RequiresKey: true,
		Steps:       []string{"Accedi a console.anthropic.com", "Apri Settings, poi API keys, e scegli Create key", "Copia la chiave che inizia con sk-ant-"},
		Suggestions: []string{"claude-sonnet-4-5", "claude-haiku-4-5", "claude-opus-4-1"}},
	{ID: "gemini", Label: "Google Gemini", Short: "GE", Tint: "#4F8DF5", Tag: "Piano gratuito", kind: "openai", baseURL: "https://generativelanguage.googleapis.com/v1beta/openai",
		Blurb: "I modelli Gemini di Google.", Cost: "Piano gratuito disponibile, con limiti di utilizzo.",
		KeyURL: "https://aistudio.google.com/app/apikey", Site: "aistudio.google.com", KeyPrefix: "AIza", RequiresKey: true,
		Steps:       []string{"Accedi ad aistudio.google.com con il tuo account Google", "Scegli Get API key, poi Create API key", "Copia la chiave che inizia con AIza"},
		Suggestions: []string{"gemini-2.5-flash", "gemini-2.5-pro"}},
	{ID: "mistral", Label: "Mistral AI", Short: "MI", Tint: "#FA7A35", Tag: "Piano gratuito", kind: "openai", baseURL: "https://api.mistral.ai/v1",
		Blurb: "I modelli Mistral, sviluppati in Europa.", Cost: "Piano Experiment gratuito oppure a consumo.",
		KeyURL: "https://console.mistral.ai/api-keys", Site: "console.mistral.ai", RequiresKey: true,
		Steps:       []string{"Accedi a console.mistral.ai", "Apri API keys e scegli Create new key", "Copia la chiave"},
		Suggestions: []string{"mistral-large-latest", "mistral-small-latest", "open-mistral-nemo"}},
	{ID: "deepseek", Label: "DeepSeek", Short: "DS", Tint: "#4D6BFE", Tag: "Basso costo", kind: "openai", baseURL: "https://api.deepseek.com/v1",
		Blurb: "Modelli DeepSeek per chat e ragionamento.", Cost: "A consumo, prezzi bassi: ricarica prima il credito.",
		KeyURL: "https://platform.deepseek.com/api_keys", Site: "platform.deepseek.com", KeyPrefix: "sk-", RequiresKey: true,
		Steps:       []string{"Accedi a platform.deepseek.com", "Apri API keys e scegli Create new API key", "Copia la chiave che inizia con sk-"},
		Suggestions: []string{"deepseek-chat", "deepseek-reasoner"}},
	{ID: "openrouter", Label: "OpenRouter", Short: "OR", Tint: "#7C8CFF", Tag: "Modelli gratuiti", kind: "openai", baseURL: "https://openrouter.ai/api/v1",
		Blurb: "Una sola chiave per centinaia di modelli: Qwen, DeepSeek, Llama, Mistral, Claude, GPT.", Cost: "A consumo; diversi modelli sono gratuiti.",
		KeyURL: "https://openrouter.ai/settings/keys", Site: "openrouter.ai", KeyPrefix: "sk-or-", RequiresKey: true,
		Steps:       []string{"Accedi a openrouter.ai", "Apri Keys e scegli Create key", "Copia la chiave che inizia con sk-or-"},
		Suggestions: []string{"qwen/qwen-2.5-72b-instruct", "deepseek/deepseek-chat", "meta-llama/llama-3.3-70b-instruct", "mistralai/mistral-large", "openai/gpt-4o-mini"}},
	{ID: "groq", Label: "Groq", Short: "GQ", Tint: "#F55036", Tag: "Piano gratuito", kind: "openai", baseURL: "https://api.groq.com/openai/v1",
		Blurb: "Modelli open-weight molto veloci (Llama, Qwen).", Cost: "Piano gratuito disponibile.",
		KeyURL: "https://console.groq.com/keys", Site: "console.groq.com", KeyPrefix: "gsk_", RequiresKey: true,
		Steps:       []string{"Accedi a console.groq.com", "Apri API Keys e scegli Create API key", "Copia la chiave che inizia con gsk_"},
		Suggestions: []string{"llama-3.3-70b-versatile", "qwen/qwen3-32b"}},
	{ID: "together_ai", Label: "Together AI", Short: "TG", Tint: "#3D8BFF", Tag: "Credito iniziale", kind: "openai", baseURL: "https://api.together.xyz/v1",
		Blurb: "Modelli open-weight ospitati da Together AI.", Cost: "A consumo, con credito iniziale.",
		KeyURL: "https://api.together.ai/settings/api-keys", Site: "api.together.ai", RequiresKey: true,
		Steps:       []string{"Accedi ad api.together.ai", "Apri Settings, poi API keys", "Copia la tua chiave"},
		Suggestions: []string{"Qwen/Qwen2.5-72B-Instruct-Turbo", "deepseek-ai/DeepSeek-V3", "meta-llama/Llama-3.3-70B-Instruct-Turbo"}},
	{ID: "fireworks_ai", Label: "Fireworks AI", Short: "FW", Tint: "#7A5CFF", Tag: "Credito iniziale", kind: "openai", baseURL: "https://api.fireworks.ai/inference/v1",
		Blurb: "Modelli open-weight ospitati da Fireworks AI.", Cost: "A consumo, con credito iniziale.",
		KeyURL: "https://fireworks.ai/account/api-keys", Site: "fireworks.ai", KeyPrefix: "fw_", RequiresKey: true,
		Steps:       []string{"Accedi a fireworks.ai", "Apri Account, poi API keys, e crea una chiave", "Copia la chiave"},
		Suggestions: []string{"accounts/fireworks/models/qwen2p5-72b-instruct", "accounts/fireworks/models/deepseek-v3"}},
	{ID: "xai", Label: "xAI", Short: "xA", Tint: "#5B6478", Tag: "A consumo", kind: "openai", baseURL: "https://api.x.ai/v1",
		Blurb: "I modelli Grok di xAI.", Cost: "A consumo.",
		KeyURL: "https://console.x.ai", Site: "console.x.ai", KeyPrefix: "xai-", RequiresKey: true,
		Steps:       []string{"Accedi a console.x.ai", "Apri API keys e scegli Create API key", "Copia la chiave che inizia con xai-"},
		Suggestions: []string{"grok-3", "grok-3-mini"}},
	{ID: "ollama", Label: "Ollama", Short: "OL", Tint: "#1F2937", Tag: "Sul tuo server", kind: "openai", SelfHosted: true, RequiresBaseURL: true,
		Blurb: "Modelli open-weight sul tuo server: i dati non escono dall'infrastruttura.", Cost: "Software gratuito, l'hardware è tuo.",
		KeyURL: "https://ollama.com/download", Site: "ollama.com",
		Steps:       []string{"Installa Ollama su un server e scarica un modello, per esempio ollama pull qwen2.5:7b", "Pubblicalo in https (reverse proxy o tunnel)", "Incolla qui l'indirizzo https"},
		Suggestions: []string{"qwen2.5:7b", "llama3.1:8b", "deepseek-r1:8b", "mistral:7b"}},
	{ID: "openai_compatible", Label: "Endpoint compatibile OpenAI", Short: "API", Tint: "#C08A00", Tag: "Sul tuo server", kind: "openai", SelfHosted: true, RequiresBaseURL: true,
		Blurb: "Qualsiasi server compatibile OpenAI: vLLM, LM Studio, TGI, LocalAI.", Cost: "L'hardware è tuo.",
		KeyURL: "https://docs.vllm.ai", Site: "il tuo server",
		Steps:       []string{"Avvia il server con l'API compatibile OpenAI attiva", "Pubblicalo in https, con l'indirizzo che termina in /v1", "Incolla l'indirizzo e, se il server la richiede, la chiave"},
		Suggestions: []string{"Qwen/Qwen2.5-7B-Instruct", "deepseek-ai/DeepSeek-R1-Distill-Qwen-7B"}},
}

// Lookup returns the catalog entry for id. "openai-compatible" is accepted
// for compatibility with the ITSM_AI_PROVIDER variable.
func Lookup(id string) (ProviderInfo, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "openai-compatible" {
		id = "openai_compatible"
	}
	for _, p := range Catalog {
		if p.ID == id {
			return p, true
		}
	}
	return ProviderInfo{}, false
}

var modelName = regexp.MustCompile(`^[A-Za-z0-9._:/@+\-]{1,200}$`)

// ValidModel reports whether a model name is acceptable.
func ValidModel(m string) bool { return modelName.MatchString(m) }

// ValidateBaseURL normalises an endpoint and, unless private addresses are
// allowed, rejects anything that could reach the server's own network (SSRF).
func ValidateBaseURL(raw string, allowPrivate bool) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return "", errors.New("l'indirizzo deve essere un URL http(s) completo")
	}
	if u.User != nil {
		return "", errors.New("l'indirizzo non deve contenere credenziali")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("l'indirizzo non deve contenere parametri")
	}
	clean := strings.TrimRight(raw, "/")
	if allowPrivate {
		return clean, nil
	}
	if u.Scheme != "https" {
		return "", errors.New("l'indirizzo deve usare https")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(ips) == 0 {
		return "", errors.New("il nome del server non si risolve")
	}
	for _, ip := range ips {
		if !publicIP(ip.IP) {
			return "", errors.New("l'indirizzo deve puntare a un server pubblico")
		}
	}
	return clean, nil
}

func publicIP(ip net.IP) bool {
	return !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() || ip.IsInterfaceLocalMulticast())
}

// SafeClient returns an HTTP client for tenant-configured endpoints. Unless
// private addresses are allowed, every connection is checked again at dial
// time, so a DNS change after validation cannot reach the internal network.
func SafeClient(allowPrivate bool, timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 10 * time.Second}
	if !allowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || !publicIP(ip) {
				return fmt.Errorf("connessione verso un indirizzo non pubblico bloccata")
			}
			return nil
		}
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = d.DialContext
	return &http.Client{Timeout: timeout, Transport: tr}
}

// Build returns a provider from the catalog. baseURL is required for
// self-hosted providers and optional for hosted ones.
func Build(id, baseURL, apiKey, model string, hc *http.Client) (Provider, error) {
	info, ok := Lookup(id)
	if !ok {
		return nil, fmt.Errorf("provider AI sconosciuto %q", id)
	}
	if !ValidModel(model) {
		return nil, errors.New("nome del modello non valido")
	}
	if info.RequiresKey && apiKey == "" {
		return nil, fmt.Errorf("%s richiede una chiave API", info.Label)
	}
	base := baseURL
	if base == "" {
		base = info.baseURL
	}
	if base == "" {
		return nil, fmt.Errorf("%s richiede l'indirizzo del server", info.Label)
	}
	base = strings.TrimRight(base, "/")
	if info.ID == "ollama" && !strings.HasSuffix(base, "/v1") {
		base += "/v1" // Ollama exposes the OpenAI-compatible API under /v1
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	if info.kind == "anthropic" {
		return &anthropic{baseURL: base, apiKey: apiKey, model: model, hc: hc}, nil
	}
	return &openAICompatible{name: info.ID, baseURL: base, apiKey: apiKey, model: model, external: !info.SelfHosted, hc: hc}, nil
}

// HTTPError is a non-2xx answer from a provider. The body is never kept:
// it can contain the prompt.
type HTTPError struct{ Status int }

func (e HTTPError) Error() string { return fmt.Sprintf("provider returned HTTP %d", e.Status) }

// Explain turns a provider error into a short message for administrators.
func Explain(err error) string {
	var he HTTPError
	switch {
	case err == nil:
		return "ok"
	case errors.As(err, &he):
		switch {
		case he.Status == 401 || he.Status == 403:
			return "chiave API non valida o senza permessi"
		case he.Status == 404:
			return "modello o indirizzo non trovato"
		case he.Status == 402 || he.Status == 429:
			return "limite di richieste raggiunto o credito esaurito"
		case he.Status >= 500:
			return fmt.Sprintf("il provider ha un problema (HTTP %d), riprova più tardi", he.Status)
		default:
			return fmt.Sprintf("richiesta rifiutata dal provider (HTTP %d)", he.Status)
		}
	case errors.Is(err, context.DeadlineExceeded):
		return "il provider non ha risposto in tempo"
	default:
		var ne net.Error
		if errors.As(err, &ne) || strings.Contains(err.Error(), "dial") {
			return "server del provider non raggiungibile"
		}
		return err.Error()
	}
}
