package ticket

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
)

// SuggestionResult is the assistant answer plus the id used to record the
// agent's decision in the AI log.
type SuggestionResult struct {
	InteractionID string        `json:"interactionId"`
	Suggestion    ai.Suggestion `json:"suggestion"`
	Meta          ai.Meta       `json:"meta"`
	Warning       string        `json:"warning,omitempty"`
}

// Suggest asks the AI gateway for a suggestion and logs the interaction.
// The measured sentiment feeds the ticket's XLA.
func (s *Service) Suggest(ctx context.Context, tenantID, id string) (SuggestionResult, error) {
	t, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return SuggestionResult{}, err
	}
	gw := s.AI
	if s.Provider != nil {
		p, err := s.Provider(ctx, tenantID)
		switch {
		case err != nil:
			slog.Warn("tenant AI provider unavailable, using the installation default", "tenant", tenantID, "err", err)
		case p != nil:
			gw = ai.NewGateway(p)
		}
	}
	sug, meta, aiErr := gw.Suggest(ctx, ai.TicketInput{Title: t.Title, Description: t.Description, Requester: t.Requester})
	res := SuggestionResult{Suggestion: sug, Meta: meta}
	if aiErr != nil {
		slog.Warn("ai suggestion fell back to heuristics", "tenant", tenantID, "ticket", id, "err", aiErr)
		res.Warning = "Il provider AI non ha risposto: suggerimento generato con regole locali."
	}
	out, err := json.Marshal(sug)
	if err != nil {
		return SuggestionResult{}, err
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO ai_interactions
			(tenant_id, ticket_id, feature, provider, model, prompt_version, redacted_input, redactions, output, fallback, latency_ms)
			VALUES ($1, $2, 'ticket.suggest', $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id`,
			tenantID, id, meta.Provider, meta.Model, meta.PromptVersion, meta.RedactedInput, meta.Redactions,
			out, meta.Fallback, meta.LatencyMS).Scan(&res.InteractionID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE tickets SET sentiment = $2 WHERE id = $1`, id, sug.Sentiment)
		return err
	})
	return res, err
}

// Decide records what the person did with a suggestion. When accepted, the
// suggested category and priority are applied to the ticket.
func (s *Service) Decide(ctx context.Context, tenantID, actor, interactionID, decision string) error {
	if decision != "accepted" && decision != "edited" && decision != "discarded" {
		return ValidationError{"decisione non valida: accepted, edited o discarded"}
	}
	if !looksLikeUUID(interactionID) {
		return ErrNotFound
	}
	var ticketID string
	var sug ai.Suggestion
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `UPDATE ai_interactions SET decision = $2, decided_at = now()
			WHERE id = $1 RETURNING ticket_id, output`, interactionID, decision).Scan(&ticketID, &raw)
		if err == pgx.ErrNoRows {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &sug); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ai.decision", "ai_interaction", interactionID, map[string]string{"decision": decision})
	})
	if err != nil || decision == "discarded" {
		return err
	}
	_, err = s.Update(ctx, tenantID, actor, ticketID, UpdateInput{Priority: &sug.Priority, Category: &sug.Category})
	return err
}
