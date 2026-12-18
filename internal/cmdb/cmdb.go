// Package cmdb implements the configuration management database (the
// configuration items of the IT estate and how they rely on each other) and
// asset management, and links both to tickets.
package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Errors are the ticket package's ones, so the API maps them the same way.
var ErrNotFound = ticket.ErrNotFound

// ValidationError is a client error with a message safe to show.
type ValidationError = ticket.ValidationError

// Service stores configuration items, relations and assets.
type Service struct {
	Pool *pgxpool.Pool
	Now  func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// CI types, statuses, environments and relation kinds.
var (
	CITypes      = []string{"service", "application", "server", "database", "network", "storage", "workstation", "printer", "cloud", "other"}
	CIStatuses   = []string{"planned", "active", "maintenance", "retired"}
	Environments = []string{"production", "staging", "test", "development"}
	// RelationKinds read "source <kind> target": the source relies on the target.
	RelationKinds = []string{"depends_on", "runs_on", "hosted_on", "uses", "connects_to"}
)

// CI is a configuration item.
type CI struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Type         string            `json:"type"`
	Status       string            `json:"status"`
	Environment  string            `json:"environment"`
	Criticality  int               `json:"criticality"`
	Owner        string            `json:"owner"`
	SupportGroup string            `json:"supportGroup"`
	Location     string            `json:"location"`
	Description  string            `json:"description"`
	Attributes   map[string]string `json:"attributes"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	// OpenTickets counts the open tickets linked to the item (read only).
	OpenTickets int `json:"openTickets"`
	// Relations counts the relations in both directions (read only).
	Relations int `json:"relations"`
}

// CIRef is a short reference to a configuration item.
type CIRef struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Criticality int    `json:"criticality"`
	// Depth is the distance in an impact analysis (1 = direct).
	Depth int `json:"depth,omitempty"`
}

// Relation links two configuration items.
type Relation struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Source CIRef  `json:"source"`
	Target CIRef  `json:"target"`
}

// TicketRef is a short reference to a ticket.
type TicketRef struct {
	ID        string    `json:"id"`
	Key       string    `json:"key"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	Priority  int       `json:"priority"`
	Requester string    `json:"requester"`
	CreatedAt time.Time `json:"createdAt"`
	LinkedBy  string    `json:"linkedBy,omitempty"`
}

// CIDetail is a configuration item with everything around it.
type CIDetail struct {
	CI
	Relations []Relation `json:"relations"`
	// Impacted lists the items that rely on this one, directly or not:
	// what stops working if this item fails.
	Impacted []CIRef `json:"impacted"`
	// DependsOn lists what this item relies on, directly or not.
	DependsOn []CIRef     `json:"dependsOn"`
	Tickets   []TicketRef `json:"tickets"`
	Assets    []AssetRef  `json:"assets"`
}

// CIQuery filters the list of configuration items.
type CIQuery struct {
	Q      string
	Type   string
	Status string
	Limit  int
	Offset int
}

// CIPage is one page of configuration items.
type CIPage struct {
	Items  []CI           `json:"items"`
	Total  int            `json:"total"`
	ByType map[string]int `json:"byType"`
}

func validIn(v string, set []string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

func uniqueViolation(err error, msg string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return ValidationError{Msg: msg}
	}
	return err
}

func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.ToLower(strings.TrimSpace(q))) + "%"
}

const ciColumns = `c.id, c.name, c.type, c.status, c.environment, c.criticality, c.owner, c.support_group, c.location, c.description, c.attributes, c.created_at, c.updated_at,
	(SELECT count(*) FROM ticket_cis tc JOIN tickets t ON t.id = tc.ticket_id WHERE tc.ci_id = c.id AND t.status NOT IN ('resolved', 'closed')),
	(SELECT count(*) FROM ci_relations r WHERE r.source_id = c.id OR r.target_id = c.id)`

func scanCI(row pgx.Row) (CI, error) {
	var c CI
	var attrs []byte
	err := row.Scan(&c.ID, &c.Name, &c.Type, &c.Status, &c.Environment, &c.Criticality, &c.Owner, &c.SupportGroup, &c.Location, &c.Description, &attrs,
		&c.CreatedAt, &c.UpdatedAt, &c.OpenTickets, &c.Relations)
	if err != nil {
		return c, err
	}
	c.Attributes = map[string]string{}
	_ = json.Unmarshal(attrs, &c.Attributes)
	return c, nil
}

// ListCIs returns one page of configuration items, with counts by type.
func (s *Service) ListCIs(ctx context.Context, tenantID string, q CIQuery) (CIPage, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	page := CIPage{Items: []CI{}, ByType: map[string]int{}}
	where, args := []string{"true"}, []any{}
	if q.Q != "" {
		args = append(args, likePattern(q.Q))
		n := len(args)
		where = append(where, "(lower(c.name) LIKE $"+itoa(n)+" OR lower(c.description) LIKE $"+itoa(n)+" OR lower(c.owner) LIKE $"+itoa(n)+
			" OR lower(c.support_group) LIKE $"+itoa(n)+" OR lower(c.location) LIKE $"+itoa(n)+" OR lower(c.attributes::text) LIKE $"+itoa(n)+")")
	}
	if q.Status != "" {
		args = append(args, q.Status)
		where = append(where, "c.status = $"+itoa(len(args)))
	}
	byTypeWhere := strings.Join(where, " AND ")
	byTypeArgs := append([]any{}, args...)
	if q.Type != "" {
		args = append(args, q.Type)
		where = append(where, "c.type = $"+itoa(len(args)))
	}
	cond := strings.Join(where, " AND ")
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM configuration_items c WHERE `+cond, args...).Scan(&page.Total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT c.type, count(*) FROM configuration_items c WHERE `+byTypeWhere+` GROUP BY c.type`, byTypeArgs...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var t string
			var n int
			if err := rows.Scan(&t, &n); err != nil {
				rows.Close()
				return err
			}
			page.ByType[t] = n
		}
		rows.Close()
		args = append(args, q.Limit, q.Offset)
		rows, err = tx.Query(ctx, `SELECT `+ciColumns+` FROM configuration_items c WHERE `+cond+`
			ORDER BY c.criticality, lower(c.name) LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCI(rows)
			if err != nil {
				return err
			}
			page.Items = append(page.Items, c)
		}
		return rows.Err()
	})
	return page, err
}

// GetCI returns a configuration item with relations, impact, tickets and assets.
func (s *Service) GetCI(ctx context.Context, tenantID, id string) (CIDetail, error) {
	var d CIDetail
	if !ticket.LooksLikeUUID(id) {
		return d, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		c, err := scanCI(tx.QueryRow(ctx, `SELECT `+ciColumns+` FROM configuration_items c WHERE c.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		d.CI = c
		if d.Relations, err = relationsTx(ctx, tx, id); err != nil {
			return err
		}
		if d.Impacted, err = walkTx(ctx, tx, id, true); err != nil {
			return err
		}
		if d.DependsOn, err = walkTx(ctx, tx, id, false); err != nil {
			return err
		}
		if d.Tickets, err = ticketsTx(ctx, tx, `JOIN ticket_cis l ON l.ticket_id = t.id WHERE l.ci_id = $1`, id); err != nil {
			return err
		}
		d.Assets, err = assetRefsTx(ctx, tx, `WHERE a.ci_id = $1`, id)
		return err
	})
	return d, err
}

func relationsTx(ctx context.Context, tx pgx.Tx, id string) ([]Relation, error) {
	rows, err := tx.Query(ctx, `SELECT r.id, r.kind, s.id, s.name, s.type, s.status, s.criticality, t.id, t.name, t.type, t.status, t.criticality
		FROM ci_relations r JOIN configuration_items s ON s.id = r.source_id JOIN configuration_items t ON t.id = r.target_id
		WHERE r.source_id = $1 OR r.target_id = $1 ORDER BY r.kind, s.name, t.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Relation{}
	for rows.Next() {
		var r Relation
		if err := rows.Scan(&r.ID, &r.Kind, &r.Source.ID, &r.Source.Name, &r.Source.Type, &r.Source.Status, &r.Source.Criticality,
			&r.Target.ID, &r.Target.Name, &r.Target.Type, &r.Target.Status, &r.Target.Criticality); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// walkTx follows the relations from one item up to 6 steps away: upward
// (who relies on it, the impact of a fault) or downward (what it relies on).
func walkTx(ctx context.Context, tx pgx.Tx, id string, up bool) ([]CIRef, error) {
	from, to := "r.target_id", "r.source_id"
	if !up {
		from, to = "r.source_id", "r.target_id"
	}
	rows, err := tx.Query(ctx, `WITH RECURSIVE walk(id, depth) AS (
			SELECT `+to+`, 1 FROM ci_relations r WHERE `+from+` = $1
			UNION
			SELECT `+to+`, w.depth + 1 FROM ci_relations r JOIN walk w ON `+from+` = w.id WHERE w.depth < 6
		)
		SELECT c.id, c.name, c.type, c.status, c.criticality, min(w.depth) FROM walk w JOIN configuration_items c ON c.id = w.id
		WHERE c.id <> $1 GROUP BY c.id ORDER BY min(w.depth), c.criticality, c.name`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CIRef{}
	for rows.Next() {
		var c CIRef
		if err := rows.Scan(&c.ID, &c.Name, &c.Type, &c.Status, &c.Criticality, &c.Depth); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func ticketsTx(ctx context.Context, tx pgx.Tx, join string, args ...any) ([]TicketRef, error) {
	rows, err := tx.Query(ctx, `SELECT t.id, t.type, t.number, t.title, t.status, t.priority, t.requester, t.created_at, l.linked_by
		FROM tickets t `+join+` ORDER BY (t.status IN ('resolved', 'closed')), t.created_at DESC LIMIT 50`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TicketRef{}
	for rows.Next() {
		var t TicketRef
		var n int64
		if err := rows.Scan(&t.ID, &t.Type, &n, &t.Title, &t.Status, &t.Priority, &t.Requester, &t.CreatedAt, &t.LinkedBy); err != nil {
			return nil, err
		}
		t.Key = ticket.KeyFor(t.Type, n)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (c *CI) normalize() error {
	c.Name = strings.TrimSpace(c.Name)
	c.Owner = strings.TrimSpace(c.Owner)
	c.SupportGroup = strings.TrimSpace(c.SupportGroup)
	c.Location = strings.TrimSpace(c.Location)
	c.Description = strings.TrimSpace(c.Description)
	if c.Name == "" || len(c.Name) > 120 {
		return ValidationError{Msg: "il nome del configuration item è obbligatorio (massimo 120 caratteri)"}
	}
	if !validIn(c.Type, CITypes) {
		return ValidationError{Msg: "tipo di configuration item non valido"}
	}
	if c.Status == "" {
		c.Status = "active"
	}
	if !validIn(c.Status, CIStatuses) {
		return ValidationError{Msg: "stato non valido: planned, active, maintenance o retired"}
	}
	if c.Environment == "" {
		c.Environment = "production"
	}
	if !validIn(c.Environment, Environments) {
		return ValidationError{Msg: "ambiente non valido: production, staging, test o development"}
	}
	if c.Criticality == 0 {
		c.Criticality = 3
	}
	if c.Criticality < 1 || c.Criticality > 4 {
		return ValidationError{Msg: "criticità non valida: da 1 (massima) a 4"}
	}
	if len(c.Description) > 5000 || len(c.Owner) > 120 || len(c.SupportGroup) > 120 || len(c.Location) > 200 {
		return ValidationError{Msg: "uno dei campi è troppo lungo"}
	}
	attrs := map[string]string{}
	for k, v := range c.Attributes {
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if len(k) > 60 || len(v) > 500 {
			return ValidationError{Msg: "attributo troppo lungo: " + k}
		}
		attrs[k] = v
	}
	if len(attrs) > 40 {
		return ValidationError{Msg: "massimo 40 attributi per configuration item"}
	}
	c.Attributes = attrs
	return nil
}

// SaveCI creates (empty ID) or updates a configuration item.
func (s *Service) SaveCI(ctx context.Context, tenantID, actor string, c CI) (CIDetail, error) {
	if err := c.normalize(); err != nil {
		return CIDetail{}, err
	}
	attrs, _ := json.Marshal(c.Attributes)
	created := c.ID == ""
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if created {
			err = tx.QueryRow(ctx, `INSERT INTO configuration_items (tenant_id, name, type, status, environment, criticality, owner, support_group, location, description, attributes, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12) RETURNING id`,
				tenantID, c.Name, c.Type, c.Status, c.Environment, c.Criticality, c.Owner, c.SupportGroup, c.Location, c.Description, attrs, s.now()).Scan(&c.ID)
		} else {
			if !ticket.LooksLikeUUID(c.ID) {
				return ErrNotFound
			}
			var tag pgconn.CommandTag
			tag, err = tx.Exec(ctx, `UPDATE configuration_items SET name = $2, type = $3, status = $4, environment = $5, criticality = $6, owner = $7,
				support_group = $8, location = $9, description = $10, attributes = $11, updated_at = $12 WHERE id = $1`,
				c.ID, c.Name, c.Type, c.Status, c.Environment, c.Criticality, c.Owner, c.SupportGroup, c.Location, c.Description, attrs, s.now())
			if err == nil && tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		if err != nil {
			return uniqueViolation(err, "esiste già un configuration item con questo nome")
		}
		action := "ci.updated"
		if created {
			action = "ci.created"
		}
		return db.Audit(ctx, tx, tenantID, actor, action, "ci", c.ID, map[string]any{"name": c.Name, "type": c.Type, "status": c.Status})
	})
	if err != nil {
		return CIDetail{}, err
	}
	return s.GetCI(ctx, tenantID, c.ID)
}

// DeleteCI removes a configuration item with its relations and links.
func (s *Service) DeleteCI(ctx context.Context, tenantID, actor, id string) error {
	if !ticket.LooksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var name string
		err := tx.QueryRow(ctx, `DELETE FROM configuration_items WHERE id = $1 RETURNING name`, id).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ci.deleted", "ci", id, map[string]string{"name": name})
	})
}

// RelationInput adds a relation: "source kind target".
type RelationInput struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Kind   string `json:"kind"`
}

// AddRelation links two configuration items.
func (s *Service) AddRelation(ctx context.Context, tenantID, actor string, in RelationInput) (Relation, error) {
	if !validIn(in.Kind, RelationKinds) {
		return Relation{}, ValidationError{Msg: "tipo di relazione non valido"}
	}
	if !ticket.LooksLikeUUID(in.Source) || !ticket.LooksLikeUUID(in.Target) {
		return Relation{}, ValidationError{Msg: "scegli i due configuration item da collegare"}
	}
	if strings.EqualFold(in.Source, in.Target) {
		return Relation{}, ValidationError{Msg: "un configuration item non può essere collegato a sé stesso"}
	}
	var out Relation
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM configuration_items WHERE id IN ($1, $2)`, in.Source, in.Target).Scan(&n); err != nil {
			return err
		}
		if n != 2 {
			return ErrNotFound
		}
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO ci_relations (tenant_id, source_id, target_id, kind) VALUES ($1, $2, $3, $4) RETURNING id`,
			tenantID, in.Source, in.Target, in.Kind).Scan(&id)
		if err != nil {
			return uniqueViolation(err, "questa relazione esiste già")
		}
		rels, err := relationsTx(ctx, tx, in.Source)
		if err != nil {
			return err
		}
		for _, r := range rels {
			if r.ID == id {
				out = r
			}
		}
		return db.Audit(ctx, tx, tenantID, actor, "ci.related", "ci", in.Source, map[string]string{"kind": in.Kind, "target": out.Target.Name})
	})
	return out, err
}

// DeleteRelation removes a relation.
func (s *Service) DeleteRelation(ctx context.Context, tenantID, actor, id string) error {
	if !ticket.LooksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var src, kind string
		err := tx.QueryRow(ctx, `DELETE FROM ci_relations WHERE id = $1 RETURNING source_id, kind`, id).Scan(&src, &kind)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ci.unrelated", "ci", src, map[string]string{"relation": id, "kind": kind})
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
