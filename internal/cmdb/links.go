package cmdb

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// TicketCI is a configuration item linked to a ticket, with what a fault of
// it means: the other open tickets on it and the items that rely on it.
type TicketCI struct {
	CIRef
	Environment  string `json:"environment"`
	SupportGroup string `json:"supportGroup"`
	Owner        string `json:"owner"`
	LinkedBy     string `json:"linkedBy"`
	// OtherOpen counts the other open tickets linked to the same item.
	OtherOpen int `json:"otherOpen"`
	// Impacted counts the items that rely on this one, directly or not;
	// Services names the business services among them.
	Impacted int      `json:"impacted"`
	Services []string `json:"services"`
}

// TicketAsset is an asset linked to a ticket.
type TicketAsset struct {
	AssetRef
	LinkedBy string `json:"linkedBy"`
}

// Links are the configuration items and assets of a ticket, plus the
// assets of its requester that could be linked.
type Links struct {
	CIs             []TicketCI    `json:"cis"`
	Assets          []TicketAsset `json:"assets"`
	RequesterAssets []AssetRef    `json:"requesterAssets"`
}

// Link kinds.
const (
	LinkCI    = "ci"
	LinkAsset = "asset"
)

func ticketExists(ctx context.Context, tx pgx.Tx, id string) error {
	if !ticket.LooksLikeUUID(id) {
		return ErrNotFound
	}
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM tickets WHERE id = $1`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// TicketLinks returns the items and assets linked to a ticket. The CI named
// in the ITIL card of the ticket is linked first, if the CMDB knows it.
func (s *Service) TicketLinks(ctx context.Context, tenantID string, t ticket.Ticket) (Links, error) {
	if err := s.SyncCIField(ctx, tenantID, t); err != nil {
		return Links{}, err
	}
	out := Links{CIs: []TicketCI{}, Assets: []TicketAsset{}, RequesterAssets: []AssetRef{}}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT c.id, c.name, c.type, c.status, c.criticality, c.environment, c.support_group, c.owner, l.linked_by,
				(SELECT count(*) FROM ticket_cis o JOIN tickets ot ON ot.id = o.ticket_id
				 WHERE o.ci_id = c.id AND o.ticket_id <> l.ticket_id AND ot.status NOT IN ('resolved', 'closed'))
			FROM ticket_cis l JOIN configuration_items c ON c.id = l.ci_id WHERE l.ticket_id = $1 ORDER BY l.created_at`, t.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var c TicketCI
			if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Status, &c.Criticality, &c.Environment, &c.SupportGroup, &c.Owner, &c.LinkedBy, &c.OtherOpen); err != nil {
				rows.Close()
				return err
			}
			out.CIs = append(out.CIs, c)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for i := range out.CIs {
			up, err := walkTx(ctx, tx, out.CIs[i].ID, true)
			if err != nil {
				return err
			}
			out.CIs[i].Impacted = len(up)
			out.CIs[i].Services = []string{}
			for _, u := range up {
				if u.Type == "service" {
					out.CIs[i].Services = append(out.CIs[i].Services, u.Name)
				}
			}
		}
		rows, err = tx.Query(ctx, `SELECT a.id, a.tag, a.name, a.category, a.status, a.assigned_to,
				CASE WHEN a.warranty_end IS NULL THEN 'none' WHEN a.warranty_end < current_date THEN 'expired'
				     WHEN a.warranty_end < current_date + 60 THEN 'expiring' ELSE 'valid' END, l.linked_by
			FROM ticket_assets l JOIN assets a ON a.id = l.asset_id WHERE l.ticket_id = $1 ORDER BY l.created_at`, t.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var a TicketAsset
			if err := rows.Scan(&a.ID, &a.Tag, &a.Name, &a.Category, &a.Status, &a.AssignedTo, &a.Warranty, &a.LinkedBy); err != nil {
				rows.Close()
				return err
			}
			out.Assets = append(out.Assets, a)
		}
		rows.Close()
		return rows.Err()
	})
	if err != nil {
		return out, err
	}
	mine, err := s.AssetsOf(ctx, tenantID, t.Requester)
	if err != nil {
		return out, err
	}
	linked := map[string]bool{}
	for _, a := range out.Assets {
		linked[a.ID] = true
	}
	for _, a := range mine {
		if !linked[a.ID] {
			out.RequesterAssets = append(out.RequesterAssets, a)
		}
	}
	return out, nil
}

// SyncCIField links the configuration items named in the "ci" field of the
// ticket's ITIL card (names separated by commas) when the CMDB knows them.
func (s *Service) SyncCIField(ctx context.Context, tenantID string, t ticket.Ticket) error {
	names := []string{}
	for _, n := range strings.Split(t.Fields["ci"], ",") {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" {
			names = append(names, n)
		}
	}
	if len(names) == 0 || t.ID == "" {
		return nil
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if err := ticketExists(ctx, tx, t.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO ticket_cis (tenant_id, ticket_id, ci_id, linked_by)
			SELECT $1, $2, c.id, 'Scheda ITIL' FROM configuration_items c WHERE lower(c.name) = ANY($3)
			ON CONFLICT DO NOTHING`, tenantID, t.ID, names)
		return err
	})
}

// Link links a configuration item or an asset to a ticket.
func (s *Service) Link(ctx context.Context, tenantID, actor, ticketID, kind, targetID string) error {
	table, col, entity := linkTable(kind)
	if table == "" {
		return ValidationError{Msg: "collegamento non valido: ci o asset"}
	}
	if !ticket.LooksLikeUUID(targetID) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if err := ticketExists(ctx, tx, ticketID); err != nil {
			return err
		}
		var name string
		err := tx.QueryRow(ctx, `SELECT `+nameCol(kind)+` FROM `+entity+` WHERE id = $1`, targetID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO `+table+` (tenant_id, ticket_id, `+col+`, linked_by) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
			tenantID, ticketID, targetID, actor)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.linked", "ticket", ticketID, map[string]string{"kind": kind, "target": name})
	})
}

// Unlink removes a link between a ticket and a configuration item or asset.
func (s *Service) Unlink(ctx context.Context, tenantID, actor, ticketID, kind, targetID string) error {
	table, col, _ := linkTable(kind)
	if table == "" {
		return ValidationError{Msg: "collegamento non valido: ci o asset"}
	}
	if !ticket.LooksLikeUUID(ticketID) || !ticket.LooksLikeUUID(targetID) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE ticket_id = $1 AND `+col+` = $2`, ticketID, targetID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.unlinked", "ticket", ticketID, map[string]string{"kind": kind, "target": targetID})
	})
}

func linkTable(kind string) (table, col, entity string) {
	switch kind {
	case LinkCI:
		return "ticket_cis", "ci_id", "configuration_items"
	case LinkAsset:
		return "ticket_assets", "asset_id", "assets"
	}
	return "", "", ""
}

func nameCol(kind string) string {
	if kind == LinkAsset {
		return "tag || ' · ' || name"
	}
	return "name"
}
