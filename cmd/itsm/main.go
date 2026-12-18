// Command itsm is the single binary of the platform. The same executable runs
// the API, the background worker, or both, so On-Prem and SaaS ship one image.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the distroless image has no zoneinfo

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/admin"
	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/auth"
	"github.com/coobox-89/itsm-open-project/internal/automation"
	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/desk"
	"github.com/coobox-89/itsm-open-project/internal/httpapi"
	"github.com/coobox-89/itsm-open-project/internal/inbound"
	"github.com/coobox-89/itsm-open-project/internal/kb"
	"github.com/coobox-89/itsm-open-project/internal/mail"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
	"github.com/coobox-89/itsm-open-project/internal/webhook"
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
  ITSM_DEV_AUTH       "true" per gli account demo senza password (admin, agente,
                      richiedente) nel tenant demo: solo per demo e sviluppo
  ITSM_PUBLIC_URL     indirizzo pubblico (es. https://alveo.example.com), per il login social
  ITSM_SESSION_SECRET segreto (almeno 32 caratteri) che firma le sessioni;
                      se manca si usa ITSM_ENCRYPTION_KEY
  ITSM_SIGNUP         "false" per chiudere la registrazione di nuovi spazi di lavoro
  ITSM_OAUTH_GOOGLE_CLIENT_ID, ITSM_OAUTH_GOOGLE_CLIENT_SECRET
  ITSM_OAUTH_MICROSOFT_CLIENT_ID, ITSM_OAUTH_MICROSOFT_CLIENT_SECRET
  ITSM_OAUTH_GITHUB_CLIENT_ID, ITSM_OAUTH_GITHUB_CLIENT_SECRET
                      app OAuth per "Continua con Google/Microsoft/GitHub";
                      URL di ritorno: <ITSM_PUBLIC_URL>/api/v1/auth/oauth/<provider>/callback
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
  ITSM_MAIL_ALLOW_PRIVATE "true" per leggere caselle di posta su indirizzi privati (on-prem)
  ITSM_WEBHOOK_ALLOW_PRIVATE "true" per inviare webhook a indirizzi privati (sistemi on-prem)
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
		plans, err := adm.PlansByOrganization(ctx, tenantID, time.Now())
		if err != nil {
			return ticket.Config{}, err
		}
		cfg := ticket.Config{Calendar: st.Calendar(), Policy: st.Policy(), Weights: w, Thresholds: th, Mode: st.Workflow, Plans: map[string]ticket.Plan{}}
		for org, p := range plans {
			cfg.Plans[org] = ticket.Plan{Name: p.Name, Calendar: p.Calendar(), Policy: p.Policy()}
		}
		return cfg, nil
	}
	auto := newAutomations(pool, svc)
	hooks := &webhook.Service{Pool: pool, Secrets: adm.Secrets, Async: func(f func()) { go f() },
		AllowPrivate: strings.EqualFold(os.Getenv("ITSM_WEBHOOK_ALLOW_PRIVATE"), "true")}
	svc.Events = func(ctx context.Context, tenantID string, ev ticket.Event) {
		// The workflow finishes even if the person who changed the ticket
		// closes the page meanwhile.
		auto.OnTicketEvent(context.WithoutCancel(ctx), tenantID, ev)
		hooks.OnTicketEvent(context.WithoutCancel(ctx), tenantID, ev)
	}
	svc.Notify = auto.SystemNotify
	auto.Mutes = func(ctx context.Context, tenantID string) automation.Mutes {
		st, err := adm.Settings(ctx, tenantID)
		if err != nil {
			return automation.Mutes{}
		}
		return automation.Mutes{Requester: st.Notifications.MuteRequester, Agents: st.Notifications.MuteAgents}
	}
	cm := &cmdb.Service{Pool: pool, Now: time.Now}
	kbs := &kb.Service{Pool: pool, Now: time.Now}
	if cmd == "seed" || (cmd == "all" && strings.EqualFold(os.Getenv("ITSM_SEED_DEMO"), "true")) {
		if err := seed(ctx, pool, svc, adm, auto); err != nil {
			return err
		}
		if err := seedModules(ctx, pool, cm, kbs); err != nil {
			return err
		}
		if cmd == "seed" {
			return nil
		}
	}

	tools := &desk.Service{Pool: pool, Tickets: svc, Move: auto.Move}
	mailIn := &inbound.Service{Pool: pool, Tickets: svc, Secrets: adm.Secrets, Own: ownAddresses(),
		AllowPrivate: strings.EqualFold(os.Getenv("ITSM_MAIL_ALLOW_PRIVATE"), "true")}

	errc := make(chan error, 2)
	if cmd == "all" || cmd == "worker" {
		w := &worker.Worker{Pool: pool, Tickets: svc, RetryEmails: auto.RetryEmails, ReadMail: mailIn.Poll, RunIdle: auto.RunIdle, Embed: svc.EmbedPending,
			Retain: func(ctx context.Context, tenantID string) (int64, error) {
				p, err := adm.ApplyRetention(ctx, tenantID, time.Now())
				return p.Tickets + p.Emails, err
			}}
		go func() { w.Run(ctx); errc <- nil }()
	}
	if cmd == "all" || cmd == "api" {
		go func() { errc <- serve(ctx, svc, adm, auto, aiInfo, cm, kbs, tools, mailIn, hooks) }()
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-errc:
		return err
	}
}

// newAutomations runs the workflows of the editor. Emails go out through
// an HTTPS email API (ITSM_MAIL_API_KEY) or SMTP (ITSM_SMTP_HOST);
// otherwise they stay in the outbox.
func newAutomations(pool *pgxpool.Pool, svc *ticket.Service) *automation.Service {
	public := os.Getenv("ITSM_PUBLIC_URL")
	if public == "" {
		public = os.Getenv("RENDER_EXTERNAL_URL")
	}
	a := &automation.Service{Pool: pool, Tickets: svc, PublicURL: public, Now: time.Now, Async: func(f func()) { go f() }}
	if m, err := mail.APIFromEnv(); err != nil {
		slog.Error("email API not configured", "err", err)
	} else if m != nil {
		a.Mailer = m
		slog.Info("email delivery configured", "api", m.Provider)
		return a
	}
	if m := mail.FromEnv(); m != nil {
		a.Mailer = m
		slog.Info("email delivery configured", "host", m.Host)
	} else {
		slog.Info("no ITSM_MAIL_API_KEY or ITSM_SMTP_HOST: emails stay in the outbox of the admin console")
	}
	return a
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

// newAuthService configures sign-in from the environment.
func newAuthService(ctx context.Context, adm *admin.Service) (*auth.Service, error) {
	key := os.Getenv("ITSM_SESSION_SECRET")
	if key == "" {
		key = os.Getenv("ITSM_ENCRYPTION_KEY")
	}
	if len(key) < 32 {
		slog.Warn("ITSM_SESSION_SECRET and ITSM_ENCRYPTION_KEY not set: sessions end when the server restarts")
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		key = hex.EncodeToString(b)
	}
	public := os.Getenv("ITSM_PUBLIC_URL")
	if public == "" {
		public = os.Getenv("RENDER_EXTERNAL_URL") // set by Render
	}
	a := &auth.Service{
		Pool:        adm.Pool,
		Key:         auth.SessionKey(key),
		Box:         adm.Secrets,
		PublicURL:   public,
		AllowSignup: !strings.EqualFold(os.Getenv("ITSM_SIGNUP"), "false"),
		Apps:        map[string]auth.App{},
		OnWorkspaceCreated: func(ctx context.Context, tenantID, org, name, email string) error {
			st := admin.Defaults()
			st.Organization = org
			if _, err := adm.SaveSettings(ctx, tenantID, name, st); err != nil {
				return err
			}
			_, err := adm.SavePerson(ctx, tenantID, name, admin.Person{Name: name, Email: email, Role: "admin", Team: "Service Desk", Active: true})
			return err
		},
	}
	for _, p := range auth.ProviderOrder {
		up := strings.ToUpper(p)
		a.Apps[p] = auth.App{ClientID: os.Getenv("ITSM_OAUTH_" + up + "_CLIENT_ID"), ClientSecret: os.Getenv("ITSM_OAUTH_" + up + "_CLIENT_SECRET")}
	}
	if strings.EqualFold(os.Getenv("ITSM_DEV_AUTH"), "true") {
		a.DemoTenantID = DemoTenantID
		if err := db.CreateTenant(ctx, adm.Pool, DemoTenantID, "Demo MSP"); err != nil {
			return nil, err
		}
		if err := a.EnsureDemoAccounts(ctx); err != nil {
			return nil, fmt.Errorf("demo accounts: %w", err)
		}
		slog.Warn("demo accounts enabled: anyone can sign in to the demo tenant without a password; never use this in production")
	}
	slog.Info("sign-in configured", "providers", a.Providers(), "signup", a.AllowSignup, "public_url", public)
	return a, nil
}

// ownAddresses are the addresses the platform sends from: mail coming from
// them is never imported, so the desk cannot answer itself.
func ownAddresses() []string {
	out := []string{}
	for _, k := range []string{"ITSM_MAIL_FROM", "ITSM_SMTP_FROM", "ITSM_SMTP_USER"} {
		v := strings.TrimSpace(os.Getenv(k))
		if i := strings.LastIndex(v, "<"); i >= 0 {
			v = strings.TrimSuffix(v[i+1:], ">")
		}
		if strings.Contains(v, "@") {
			out = append(out, strings.ToLower(strings.TrimSpace(v)))
		}
	}
	return out
}

func serve(ctx context.Context, svc *ticket.Service, adm *admin.Service, auto *automation.Service, ai aiInfo, cm *cmdb.Service, kbs *kb.Service, tools *desk.Service, mailIn *inbound.Service, hooks *webhook.Service) error {
	addr := os.Getenv("ITSM_ADDR")
	if addr == "" {
		addr = ":8080"
		if port := os.Getenv("PORT"); port != "" { // set by hosting platforms such as Render
			addr = ":" + port
		}
	}
	authSvc, err := newAuthService(ctx, adm)
	if err != nil {
		return err
	}
	opts := httpapi.Options{Tickets: svc, Admin: adm, Auth: authSvc, AIEnabled: ai.enabled, AIProvider: ai.provider, AIModel: ai.model,
		Automations: auto, SMTPConfigured: auto.Mailer != nil,
		CMDB: cm, KB: kbs, Desk: tools, Inbound: mailIn, Webhooks: hooks}
	// Raised only by test runs that sign in many times from one address.
	if n, err := strconv.Atoi(os.Getenv("ITSM_AUTH_RATE_LIMIT")); err == nil && n > 0 {
		opts.AuthRateLimit = n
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
