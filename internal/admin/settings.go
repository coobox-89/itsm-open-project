// Package admin holds the tenant configuration edited from the admin
// console: service hours, SLA targets, XLA weights, categories and people.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
	"github.com/coobox-89/itsm-open-project/internal/sla"
	"github.com/coobox-89/itsm-open-project/internal/xla"
)

// ErrNotFound is returned when a record does not exist in the tenant.
var ErrNotFound = errors.New("not found")

// ValidationError is a client error with a message safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// Hours is the service calendar.
type Hours struct {
	Timezone string `json:"timezone"`
	Start    string `json:"start"` // "09:00"
	End      string `json:"end"`   // "18:00"
	// Workdays uses ISO numbering: 1 = Monday ... 7 = Sunday.
	Workdays         []int `json:"workdays"`
	NationalHolidays bool  `json:"nationalHolidays"`
}

// SLATargets are resolution targets in business minutes per priority.
type SLATargets struct {
	P1 int `json:"p1"`
	P2 int `json:"p2"`
	P3 int `json:"p3"`
	P4 int `json:"p4"`
}

// XLA are the experience index weights and thresholds.
type XLA struct {
	CSAT          float64 `json:"csat"`
	CES           float64 `json:"ces"`
	Sentiment     float64 `json:"sentiment"`
	ReopenPenalty float64 `json:"reopenPenalty"`
	Good          float64 `json:"good"`
	Warning       float64 `json:"warning"`
}

// Assistant controls how the AI assistant behaves for the tenant. The
// provider itself and its key are set by the operator in the environment.
type Assistant struct {
	Enabled      bool `json:"enabled"`
	Redaction    bool `json:"redaction"`
	HumanReview  bool `json:"humanReview"`
	SuggestOnNew bool `json:"suggestOnNew"`
}

// Notifications switch off the messages the platform sends by itself; the
// zero value sends them all.
type Notifications struct {
	// MuteRequester stops the emails to requesters (ticket received,
	// replies, resolution).
	MuteRequester bool `json:"muteRequester"`
	// MuteAgents stops the emails to agents (assignments, replies of the
	// requester, SLA breaches); in-app notifications stay.
	MuteAgents bool `json:"muteAgents"`
}

// Retention says after how many days old records are deleted; 0 keeps them.
type Retention struct {
	// ClosedTickets deletes the tickets closed for this many days, with
	// their messages, files and time.
	ClosedTickets int `json:"closedTickets"`
	// MailLog deletes the emails sent and received older than this.
	MailLog int `json:"mailLog"`
}

// Settings is the whole tenant configuration.
type Settings struct {
	Organization string     `json:"organization"`
	Hours        Hours      `json:"hours"`
	SLA          SLATargets `json:"sla"`
	XLA          XLA        `json:"xla"`
	Assistant    Assistant  `json:"assistant"`
	// Workflow is the model incidents and service requests follow: "itil"
	// (first and second level) or "swarming" (a swarm led by an owner).
	Workflow string `json:"workflow"`
	// Notifications control the messages the platform sends by itself.
	Notifications Notifications `json:"notifications"`
	// Retention deletes old records; the zero value keeps everything.
	Retention Retention  `json:"retention"`
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
}

// Defaults are the starter settings of a new tenant.
func Defaults() Settings {
	p := sla.DefaultPolicy().ResolutionMinutes
	w, th := xla.DefaultWeights(), xla.DefaultThresholds()
	return Settings{
		Organization: "La mia organizzazione",
		Hours:        Hours{Timezone: "Europe/Rome", Start: "09:00", End: "18:00", Workdays: []int{1, 2, 3, 4, 5}, NationalHolidays: true},
		SLA:          SLATargets{P1: p[1], P2: p[2], P3: p[3], P4: p[4]},
		XLA:          XLA{CSAT: w.CSAT, CES: w.CES, Sentiment: w.Sentiment, ReopenPenalty: w.ReopenPenalty, Good: th.Good, Warning: th.Warning},
		Assistant:    Assistant{Enabled: true, Redaction: true, HumanReview: true},
		Workflow:     "itil",
	}
}

func parseClock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, ValidationError{fmt.Sprintf("orario non valido: %q (usa HH:MM)", s)}
	}
	return t.Hour()*60 + t.Minute(), nil
}

// Validate checks the settings and normalises them.
func (s *Settings) Validate() error {
	s.Organization = strings.TrimSpace(s.Organization)
	if s.Organization == "" || len(s.Organization) > 120 {
		return ValidationError{"il nome dell'organizzazione è obbligatorio"}
	}
	if _, err := time.LoadLocation(s.Hours.Timezone); err != nil {
		return ValidationError{"fuso orario non valido"}
	}
	start, err := parseClock(s.Hours.Start)
	if err != nil {
		return err
	}
	end, err := parseClock(s.Hours.End)
	if err != nil {
		return err
	}
	if end <= start {
		return ValidationError{"l'orario di chiusura deve seguire quello di apertura"}
	}
	if len(s.Hours.Workdays) == 0 {
		return ValidationError{"indica almeno un giorno lavorativo"}
	}
	for _, d := range s.Hours.Workdays {
		if d < 1 || d > 7 {
			return ValidationError{"giorno lavorativo non valido"}
		}
	}
	for _, m := range []int{s.SLA.P1, s.SLA.P2, s.SLA.P3, s.SLA.P4} {
		if m < 15 || m > 60*24*60 {
			return ValidationError{"ogni obiettivo SLA va da 15 minuti a 60 giorni lavorativi"}
		}
	}
	if !(s.SLA.P1 <= s.SLA.P2 && s.SLA.P2 <= s.SLA.P3 && s.SLA.P3 <= s.SLA.P4) {
		return ValidationError{"gli obiettivi SLA devono crescere da P1 a P4"}
	}
	if s.Workflow == "" {
		s.Workflow = "itil"
	}
	if s.Workflow != "itil" && s.Workflow != "swarming" {
		return ValidationError{"modello di workflow non valido: usa itil o swarming"}
	}
	for _, d := range []int{s.Retention.ClosedTickets, s.Retention.MailLog} {
		if d != 0 && (d < 30 || d > 3650) {
			return ValidationError{"la conservazione va da 30 a 3650 giorni (0: per sempre)"}
		}
	}
	x := s.XLA
	if x.CSAT < 0 || x.CES < 0 || x.Sentiment < 0 || x.CSAT+x.CES+x.Sentiment == 0 {
		return ValidationError{"i pesi XLA devono essere positivi e non tutti zero"}
	}
	if x.ReopenPenalty < 0 || x.ReopenPenalty > 50 {
		return ValidationError{"la penalità per riapertura va da 0 a 50 punti"}
	}
	if !(0 < x.Warning && x.Warning < x.Good && x.Good <= 100) {
		return ValidationError{"le soglie XLA devono rispettare 0 < attenzione < buona ≤ 100"}
	}
	return nil
}

// Calendar builds the SLA calendar described by the settings.
func (s Settings) Calendar() sla.Calendar {
	loc, err := time.LoadLocation(s.Hours.Timezone)
	if err != nil {
		loc = time.UTC
	}
	start, _ := parseClock(s.Hours.Start)
	end, _ := parseClock(s.Hours.End)
	days := map[time.Weekday]bool{}
	for _, d := range s.Hours.Workdays {
		days[time.Weekday(d%7)] = true
	}
	cal := sla.Calendar{Location: loc, Workdays: days, Start: start, End: end}
	if s.Hours.NationalHolidays {
		cal.Holidays = sla.ItalianHoliday
	}
	return cal
}

// Policy returns the SLA policy described by the settings.
func (s Settings) Policy() sla.Policy {
	return sla.Policy{ResolutionMinutes: map[int]int{1: s.SLA.P1, 2: s.SLA.P2, 3: s.SLA.P3, 4: s.SLA.P4}}
}

// Weights returns the XLA weights and thresholds.
func (s Settings) Weights() (xla.Weights, xla.Thresholds) {
	return xla.Weights{CSAT: s.XLA.CSAT, CES: s.XLA.CES, Sentiment: s.XLA.Sentiment, ReopenPenalty: s.XLA.ReopenPenalty},
		xla.Thresholds{Good: s.XLA.Good, Warning: s.XLA.Warning}
}

// Service reads and writes tenant configuration.
type Service struct {
	Pool *pgxpool.Pool
	// Secrets encrypts provider API keys; nil means keys cannot be stored.
	Secrets *secret.Box
	// AllowPrivateAI lets tenants point AI connections at private addresses
	// (on-prem installations with a local model server).
	AllowPrivateAI bool
}

// Settings returns the tenant settings, or the defaults when none are saved.
func (s *Service) Settings(ctx context.Context, tenantID string) (Settings, error) {
	out := Defaults()
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		var at time.Time
		err := tx.QueryRow(ctx, `SELECT data, updated_at FROM tenant_settings`).Scan(&raw, &at)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			return err
		}
		out.UpdatedAt = &at
		return nil
	})
	return out, err
}

// SaveSettings validates and stores the settings, with an audit event.
func (s *Service) SaveSettings(ctx context.Context, tenantID, actor string, in Settings) (Settings, error) {
	if err := in.Validate(); err != nil {
		return Settings{}, err
	}
	in.UpdatedAt = nil
	raw, err := json.Marshal(in)
	if err != nil {
		return Settings{}, err
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO tenant_settings (tenant_id, data, updated_at) VALUES ($1, $2, now())
			ON CONFLICT (tenant_id) DO UPDATE SET data = EXCLUDED.data, updated_at = now()`, tenantID, raw); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "settings.updated", "tenant", tenantID, in)
	})
	if err != nil {
		return Settings{}, err
	}
	return s.Settings(ctx, tenantID)
}
