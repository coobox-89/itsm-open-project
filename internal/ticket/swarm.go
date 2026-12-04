package ticket

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// SwarmInput names the expert who joins or leaves a ticket's swarm.
type SwarmInput struct {
	Member string `json:"member"`
}

// JoinSwarm adds an expert to the swarm of a ticket. It works only in the
// swarming model, for ticket types whose process has a swarm stage.
func (s *Service) JoinSwarm(ctx context.Context, tenantID, actor, id string, in SwarmInput) (Ticket, error) {
	return s.changeSwarm(ctx, tenantID, actor, id, in, true)
}

// LeaveSwarm removes an expert from the swarm.
func (s *Service) LeaveSwarm(ctx context.Context, tenantID, actor, id string, in SwarmInput) (Ticket, error) {
	return s.changeSwarm(ctx, tenantID, actor, id, in, false)
}

func (s *Service) changeSwarm(ctx context.Context, tenantID, actor, id string, in SwarmInput, join bool) (Ticket, error) {
	cfg, err := s.config(ctx, tenantID)
	if err != nil {
		return Ticket{}, err
	}
	member := strings.TrimSpace(in.Member)
	if member == "" || len(member) > 120 {
		return Ticket{}, ValidationError{"indica chi entra o esce dallo sciame"}
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cur, err := getTx(ctx, tx, id)
		if err != nil {
			return err
		}
		swarmed := false
		for _, st := range cfg.workflow(cur.Type).Stages {
			swarmed = swarmed || st.Swarm
		}
		if cfg.Mode != ModeSwarming || !swarmed {
			return ValidationError{"lo sciame si usa con il modello swarming, nei processi che hanno una fase di sciame"}
		}
		action := "ticket.swarm_joined"
		if join {
			if cur.Status == "resolved" || cur.Status == "closed" {
				return ValidationError{"il ticket è già risolto: riaprilo per coinvolgere lo sciame"}
			}
			if strings.EqualFold(member, cur.Assignee) {
				return ValidationError{member + " è già l'owner del ticket"}
			}
			tag, err := tx.Exec(ctx, `INSERT INTO ticket_swarm (tenant_id, ticket_id, member, added_at) VALUES ($1, $2, $3, $4)
				ON CONFLICT DO NOTHING`, tenantID, id, member, s.Now())
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
		} else {
			action = "ticket.swarm_left"
			tag, err := tx.Exec(ctx, `DELETE FROM ticket_swarm WHERE ticket_id = $1 AND member = $2`, id, member)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return nil
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE tickets SET updated_at = $2 WHERE id = $1`, id, s.Now()); err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, action, "ticket", id, map[string]any{"member": member})
	})
	if err != nil {
		return Ticket{}, err
	}
	return s.Get(ctx, tenantID, id)
}
