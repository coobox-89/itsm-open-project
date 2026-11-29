// Command itsm is the single binary of the platform. The same executable runs
// the API, the background worker, or both, so On-Prem and SaaS ship one image.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/httpapi"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/worker"
	"github.com/coobox-89/itsm-open-project/web"
)

// DemoTenantID is created by `itsm seed` and used by the development login.
const DemoTenantID = "00000000-0000-4000-8000-000000000001"

const usage = `uso: itsm <comando>

comandi:
  all       migra il database, avvia API e worker (default per Docker Compose)
  api       avvia solo l'API HTTP
  worker    avvia solo il worker
  migrate   applica le migrazioni ed esce
  seed      crea il tenant demo con alcuni ticket di esempio

configurazione (variabili d'ambiente):
  ITSM_DATABASE_URL   stringa di connessione PostgreSQL (obbligatoria)
  ITSM_ADDR           indirizzo di ascolto (default :8080)
  ITSM_DEV_AUTH       "true" per usare il tenant demo senza login (solo sviluppo)
  ITSM_SEED_DEMO      "true" per creare i dati demo all'avvio di "all" (se mancano)
  PORT                porta di ascolto se ITSM_ADDR non è impostata
  ITSM_ENCRYPTION_KEY segreto (almeno 32 caratteri) che cifra le chiavi API dei provider
                      salvate dalla console; va conservato insieme ai backup del database
  ITSM_AI_ALLOW_PRIVATE_URLS "true" per collegare provider su indirizzi privati (on-prem)
  ITSM_AI_PROVIDER    provider predefinito dell'installazione: none, openai, anthropic,
                      gemini, mistral, deepseek, openrouter, groq, together_ai,
                      fireworks_ai, xai, ollama, openai-compatible
  ITSM_AI_BASE_URL    endpoint del provider (obbligatorio per ollama e openai-compatible)
  ITSM_AI_API_KEY     chiave API del provider
  ITSM_AI_MODEL       nome del modello
`

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	cmd := "all"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	if err := run(cmd); err != nil {
		fmt.Fprintln(os.Stderr, "errore:", err)
		os.Exit(1)
	}
}

func run(cmd string) error {
	switch cmd {
	case "all", "api", "worker", "migrate", "seed":
	case "-h", "--help", "help":
		fmt.Print(usage)
		return nil
	default:
		fmt.Print(usage)
		return fmt.Errorf("comando sconosciuto %q", cmd)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	url := os.Getenv("ITSM_DATABASE_URL")
	if url == "" {
		return errors.New("ITSM_DATABASE_URL non impostata")
	}
	pool, err := db.Open(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	if cmd == "migrate" || cmd == "all" || cmd == "seed" {
		if err := db.Migrate(ctx, pool); err != nil {
			return fmt.Errorf("migrazioni: %w", err)
		}
		slog.Info("database migrated")
	}
	if cmd == "migrate" {
		return nil
	}

	svc, aiInfo, err := newTicketService(pool)
	if err != nil {
		return err
	}
	adm := &admin.Service{Pool: pool, AllowPrivateAI: strings.EqualFold(os.Getenv("ITSM_AI_ALLOW_PRIVATE_URLS"), "true")}
	if box, err := secret.New(os.Getenv("ITSM_ENCRYPTION_KEY")); err == nil {
		adm.Secrets = box
	} else {
		slog.Warn("ITSM_ENCRYPTION_KEY not set: tenants cannot store AI provider keys")
	}
	svc.Provider = adm.ActiveAIProvider
	svc.Settings = func(ctx context.Context, tenantID string) (ticket.Config, error) {
		st, err := adm.Settings(ctx, tenantID)
		if err != nil {
			return ticket.Config{}, err
		}
		w, th := st.Weights()
		return ticket.Config{Calendar: st.Calendar(), Policy: st.Policy(), Weights: w, Thresholds: th}, nil
	}
	if cmd == "seed" || (cmd == "all" && strings.EqualFold(os.Getenv("ITSM_SEED_DEMO"), "true")) {
		if err := seed(ctx, pool, svc, adm); err != nil {
			return err
		}
		if cmd == "seed" {
			return nil
		}
	}

	errc := make(chan error, 2)
	if cmd == "all" || cmd == "worker" {
		w := &worker.Worker{Pool: pool, Tickets: svc}
		go func() { w.Run(ctx); errc <- nil }()
	}
	if cmd == "all" || cmd == "api" {
		go func() { errc <- serve(ctx, svc, adm, aiInfo) }()
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-errc:
		return err
	}
}

// aiInfo describes the configured AI provider for the admin console.
type aiInfo struct {
	enabled         bool
	provider, model string
}

func newTicketService(pool *pgxpool.Pool) (*ticket.Service, aiInfo, error) {
	cal, err := sla.DefaultItalianCalendar()
	if err != nil {
		return nil, aiInfo{}, err
	}
	p, err := ai.NewProvider(ai.Config{
		Provider: os.Getenv("ITSM_AI_PROVIDER"),
		BaseURL:  os.Getenv("ITSM_AI_BASE_URL"),
		APIKey:   os.Getenv("ITSM_AI_API_KEY"),
		Model:    os.Getenv("ITSM_AI_MODEL"),
	}, &http.Client{Timeout: 45 * time.Second})
	if err != nil {
		return nil, aiInfo{}, fmt.Errorf("configurazione AI: %w", err)
	}
	info := aiInfo{}
	if p == nil {
		slog.Info("AI provider not configured: using local heuristics")
	} else {
		info = aiInfo{enabled: true, provider: p.Name(), model: p.Model()}
		slog.Info("AI provider configured", "provider", p.Name(), "model", p.Model(), "external", p.External())
	}
	return &ticket.Service{
		Pool:     pool,
		Calendar: cal,
		Policy:   sla.DefaultPolicy(),
		AI:       ai.NewGateway(p),
		Now:      time.Now,
	}, info, nil
}

func serve(ctx context.Context, svc *ticket.Service, adm *admin.Service, ai aiInfo) error {
	addr := os.Getenv("ITSM_ADDR")
	if addr == "" {
		addr = ":8080"
		if port := os.Getenv("PORT"); port != "" { // set by hosting platforms such as Render
			addr = ":" + port
		}
	}
	opts := httpapi.Options{Tickets: svc, Admin: adm, AIEnabled: ai.enabled, AIProvider: ai.provider, AIModel: ai.model}
	if strings.EqualFold(os.Getenv("ITSM_DEV_AUTH"), "true") {
		opts.DevTenantID = DemoTenantID
		slog.Warn("development login enabled: every request runs as the demo tenant; never use this in production")
	}
	if dist, err := fs.Sub(web.Dist, "dist"); err == nil {
		if _, err := fs.Stat(dist, "index.html"); err == nil {
			opts.Web = dist
		}
	}
	srv := &http.Server{Addr: addr, Handler: httpapi.New(opts), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	slog.Info("api listening", "addr", addr, "web", opts.Web != nil)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
