package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// Asset categories and lifecycle statuses.
var (
	AssetCategories = []string{"laptop", "desktop", "monitor", "phone", "tablet", "server", "network", "printer", "peripheral", "vehicle", "furniture", "other"}
	AssetStatuses   = []string{"ordered", "in_stock", "in_use", "in_repair", "retired", "disposed"}
)

// WarrantyWindow is how far ahead an expiring warranty is flagged.
const WarrantyWindow = 60 * 24 * time.Hour

// Asset is something the organisation owns, from purchase to disposal.
type Asset struct {
	ID           string   `json:"id"`
	Tag          string   `json:"tag"`
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Status       string   `json:"status"`
	Manufacturer string   `json:"manufacturer"`
	Model        string   `json:"model"`
	Serial       string   `json:"serial"`
	AssignedTo   string   `json:"assignedTo"`
	Location     string   `json:"location"`
	Supplier     string   `json:"supplier"`
	PurchaseDate string   `json:"purchaseDate"` // YYYY-MM-DD or empty
	Cost         *float64 `json:"cost"`
	WarrantyEnd  string   `json:"warrantyEnd"` // YYYY-MM-DD or empty
	CIID         string   `json:"ciId"`
	Notes        string   `json:"notes"`
	// Read only.
	CIName      string    `json:"ciName"`
	Warranty    string    `json:"warranty"` // valid, expiring, expired, none
	OpenTickets int       `json:"openTickets"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// AssetRef is a short reference to an asset.
type AssetRef struct {
	ID         string `json:"id"`
	Tag        string `json:"tag"`
	Name       string `json:"name"`
	Category   string `json:"category"`
	Status     string `json:"status"`
	AssignedTo string `json:"assignedTo"`
	Warranty   string `json:"warranty"`
}

// AssetEvent is one step of an asset's life.
type AssetEvent struct {
	Actor  string    `json:"actor"`
	Action string    `json:"action"`
	Detail string    `json:"detail"`
	At     time.Time `json:"at"`
}

// AssetDetail is an asset with its history and tickets.
type AssetDetail struct {
	Asset
	Events  []AssetEvent `json:"events"`
	Tickets []TicketRef  `json:"tickets"`
}

// AssetQuery filters the asset register.
type AssetQuery struct {
	Q          string
	Category   string
	Status     string
	AssignedTo string
	// Warranty is "expiring" (within WarrantyWindow) or "expired".
	Warranty string
	Limit    int
	Offset   int
}

// AssetStats summarises the register.
type AssetStats struct {
	Total            int     `json:"total"`
	InUse            int     `json:"inUse"`
	InStock          int     `json:"inStock"`
	InRepair         int     `json:"inRepair"`
	Retired          int     `json:"retired"`
	WarrantyExpiring int     `json:"warrantyExpiring"`
	WarrantyExpired  int     `json:"warrantyExpired"`
	Value            float64 `json:"value"`
}

// AssetPage is one page of the register.
type AssetPage struct {
	Items []Asset    `json:"items"`
	Total int        `json:"total"`
	Stats AssetStats `json:"stats"`
}

const assetColumns = `a.id, a.tag, a.name, a.category, a.status, a.manufacturer, a.model, a.serial, a.assigned_to, a.location, a.supplier,
	coalesce(to_char(a.purchase_date, 'YYYY-MM-DD'), ''), a.cost::float8, coalesce(to_char(a.warranty_end, 'YYYY-MM-DD'), ''),
	coalesce(a.ci_id::text, ''), coalesce(c.name, ''), a.notes, a.created_at, a.updated_at,
	CASE WHEN a.warranty_end IS NULL THEN 'none' WHEN a.warranty_end < current_date THEN 'expired'
	     WHEN a.warranty_end < current_date + 60 THEN 'expiring' ELSE 'valid' END,
	(SELECT count(*) FROM ticket_assets ta JOIN tickets t ON t.id = ta.ticket_id WHERE ta.asset_id = a.id AND t.status NOT IN ('resolved', 'closed'))`

func scanAsset(row pgx.Row) (Asset, error) {
	var a Asset
	err := row.Scan(&a.ID, &a.Tag, &a.Name, &a.Category, &a.Status, &a.Manufacturer, &a.Model, &a.Serial, &a.AssignedTo, &a.Location, &a.Supplier,
		&a.PurchaseDate, &a.Cost, &a.WarrantyEnd, &a.CIID, &a.CIName, &a.Notes, &a.CreatedAt, &a.UpdatedAt, &a.Warranty, &a.OpenTickets)
	return a, err
}

// ListAssets returns one page of the register with its summary.
func (s *Service) ListAssets(ctx context.Context, tenantID string, q AssetQuery) (AssetPage, error) {
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	page := AssetPage{Items: []Asset{}}
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+itoa(len(args))))
	}
	if q.Q != "" {
		add(`(lower(a.tag) LIKE $? OR lower(a.name) LIKE $? OR lower(a.serial) LIKE $? OR lower(a.assigned_to) LIKE $?
			OR lower(a.model) LIKE $? OR lower(a.manufacturer) LIKE $? OR lower(a.location) LIKE $?)`, likePattern(q.Q))
	}
	if q.Category != "" {
		add("a.category = $?", q.Category)
	}
	if q.Status != "" {
		add("a.status = $?", q.Status)
	}
	if q.AssignedTo != "" {
		add("lower(a.assigned_to) = $?", strings.ToLower(strings.TrimSpace(q.AssignedTo)))
	}
	switch q.Warranty {
	case "expiring":
		where = append(where, "a.warranty_end >= current_date AND a.warranty_end < current_date + 60 AND a.status NOT IN ('retired', 'disposed')")
	case "expired":
		where = append(where, "a.warranty_end < current_date AND a.status NOT IN ('retired', 'disposed')")
	}
	cond := strings.Join(where, " AND ")
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		st := &page.Stats
		if err := tx.QueryRow(ctx, `SELECT count(*),
				count(*) FILTER (WHERE status = 'in_use'), count(*) FILTER (WHERE status = 'in_stock'),
				count(*) FILTER (WHERE status = 'in_repair'), count(*) FILTER (WHERE status IN ('retired', 'disposed')),
				count(*) FILTER (WHERE warranty_end >= current_date AND warranty_end < current_date + 60 AND status NOT IN ('retired', 'disposed')),
				count(*) FILTER (WHERE warranty_end < current_date AND status NOT IN ('retired', 'disposed')),
				coalesce(sum(cost) FILTER (WHERE status NOT IN ('retired', 'disposed')), 0)::float8
			FROM assets`).Scan(&st.Total, &st.InUse, &st.InStock, &st.InRepair, &st.Retired, &st.WarrantyExpiring, &st.WarrantyExpired, &st.Value); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM assets a WHERE `+cond, args...).Scan(&page.Total); err != nil {
			return err
		}
		args = append(args, q.Limit, q.Offset)
		rows, err := tx.Query(ctx, `SELECT `+assetColumns+` FROM assets a LEFT JOIN configuration_items c ON c.id = a.ci_id WHERE `+cond+`
			ORDER BY a.number DESC LIMIT $`+itoa(len(args)-1)+` OFFSET $`+itoa(len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAsset(rows)
			if err != nil {
				return err
			}
			page.Items = append(page.Items, a)
		}
		return rows.Err()
	})
	return page, err
}

// GetAsset returns an asset with its history and tickets.
func (s *Service) GetAsset(ctx context.Context, tenantID, id string) (AssetDetail, error) {
	var d AssetDetail
	if !ticket.LooksLikeUUID(id) {
		return d, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		a, err := scanAsset(tx.QueryRow(ctx, `SELECT `+assetColumns+` FROM assets a LEFT JOIN configuration_items c ON c.id = a.ci_id WHERE a.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		d.Asset = a
		rows, err := tx.Query(ctx, `SELECT actor, action, detail, at FROM asset_events WHERE asset_id = $1 ORDER BY at DESC, id DESC LIMIT 100`, id)
		if err != nil {
			return err
		}
		d.Events = []AssetEvent{}
		for rows.Next() {
			var e AssetEvent
			if err := rows.Scan(&e.Actor, &e.Action, &e.Detail, &e.At); err != nil {
				rows.Close()
				return err
			}
			d.Events = append(d.Events, e)
		}
		rows.Close()
		d.Tickets, err = ticketsTx(ctx, tx, `JOIN ticket_assets l ON l.ticket_id = t.id WHERE l.asset_id = $1`, id)
		return err
	})
	return d, err
}

func assetRefsTx(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]AssetRef, error) {
	rows, err := tx.Query(ctx, `SELECT a.id, a.tag, a.name, a.category, a.status, a.assigned_to,
			CASE WHEN a.warranty_end IS NULL THEN 'none' WHEN a.warranty_end < current_date THEN 'expired'
			     WHEN a.warranty_end < current_date + 60 THEN 'expiring' ELSE 'valid' END
		FROM assets a `+where+` ORDER BY a.tag LIMIT 100`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AssetRef{}
	for rows.Next() {
		var a AssetRef
		if err := rows.Scan(&a.ID, &a.Tag, &a.Name, &a.Category, &a.Status, &a.AssignedTo, &a.Warranty); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func validDate(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (a *Asset) normalize() error {
	for _, p := range []*string{&a.Tag, &a.Name, &a.Manufacturer, &a.Model, &a.Serial, &a.AssignedTo, &a.Location, &a.Supplier, &a.PurchaseDate, &a.WarrantyEnd, &a.CIID, &a.Notes} {
		*p = strings.TrimSpace(*p)
	}
	a.Tag = strings.ToUpper(a.Tag)
	if a.Name == "" || len(a.Name) > 160 {
		return ValidationError{Msg: "il nome dell'asset è obbligatorio (massimo 160 caratteri)"}
	}
	if len(a.Tag) > 60 {
		return ValidationError{Msg: "il codice asset è troppo lungo (massimo 60 caratteri)"}
	}
	if !validIn(a.Category, AssetCategories) {
		return ValidationError{Msg: "categoria di asset non valida"}
	}
	if a.Status == "" {
		a.Status = "in_stock"
	}
	if !validIn(a.Status, AssetStatuses) {
		return ValidationError{Msg: "stato dell'asset non valido"}
	}
	// Handing an asset to someone puts it in use (taking it back is
	// handled in SaveAsset: servers and network gear are in use unassigned).
	if a.AssignedTo != "" && a.Status == "in_stock" {
		a.Status = "in_use"
	}
	if a.Status == "disposed" || a.Status == "retired" {
		a.AssignedTo = ""
	}
	if !validDate(a.PurchaseDate) || !validDate(a.WarrantyEnd) {
		return ValidationError{Msg: "date non valide: usa AAAA-MM-GG"}
	}
	if a.PurchaseDate != "" && a.WarrantyEnd != "" && a.WarrantyEnd < a.PurchaseDate {
		return ValidationError{Msg: "la garanzia non può finire prima dell'acquisto"}
	}
	if a.Cost != nil && (*a.Cost < 0 || *a.Cost > 9_999_999_999) {
		return ValidationError{Msg: "costo non valido"}
	}
	if a.CIID != "" && !ticket.LooksLikeUUID(a.CIID) {
		return ValidationError{Msg: "configuration item non valido"}
	}
	if len(a.Notes) > 5000 {
		return ValidationError{Msg: "le note sono troppo lunghe (massimo 5.000 caratteri)"}
	}
	for _, v := range []string{a.Manufacturer, a.Model, a.Serial, a.AssignedTo, a.Location, a.Supplier} {
		if len(v) > 200 {
			return ValidationError{Msg: "uno dei campi è troppo lungo"}
		}
	}
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

var assetStatusLabel = map[string]string{"ordered": "Ordinato", "in_stock": "In magazzino", "in_use": "In uso", "in_repair": "In riparazione", "retired": "Dismesso", "disposed": "Smaltito"}

// SaveAsset creates (empty ID) or updates an asset and records what changed
// in its history: status, assignment and location.
func (s *Service) SaveAsset(ctx context.Context, tenantID, actor string, a Asset) (AssetDetail, error) {
	if err := a.normalize(); err != nil {
		return AssetDetail{}, err
	}
	created := a.ID == ""
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		event := func(action, detail string) error {
			_, err := tx.Exec(ctx, `INSERT INTO asset_events (tenant_id, asset_id, actor, action, detail, at) VALUES ($1, $2, $3, $4, $5, $6)`,
				tenantID, a.ID, actor, action, detail, s.now())
			return err
		}
		args := []any{a.Name, a.Category, a.Status, a.Manufacturer, a.Model, a.Serial, a.AssignedTo, a.Location, a.Supplier,
			nullable(a.PurchaseDate), a.Cost, nullable(a.WarrantyEnd), nullable(a.CIID), a.Notes, s.now()}
		var old Asset
		var err error
		if created {
			var number int64
			err = tx.QueryRow(ctx, `INSERT INTO assets (tenant_id, tag, name, category, status, manufacturer, model, serial, assigned_to, location, supplier,
					purchase_date, cost, warranty_end, ci_id, notes, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $17) RETURNING id, number`,
				append([]any{tenantID, coalesceTag(a.Tag)}, args...)...).Scan(&a.ID, &number)
			if err == nil && a.Tag == "" {
				a.Tag = fmt.Sprintf("AST-%05d", number)
				_, err = tx.Exec(ctx, `UPDATE assets SET tag = $2 WHERE id = $1`, a.ID, a.Tag)
			}
		} else {
			if !ticket.LooksLikeUUID(a.ID) {
				return ErrNotFound
			}
			old, err = scanAsset(tx.QueryRow(ctx, `SELECT `+assetColumns+` FROM assets a LEFT JOIN configuration_items c ON c.id = a.ci_id WHERE a.id = $1 FOR UPDATE OF a`, a.ID))
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err == nil {
				if a.Tag == "" {
					a.Tag = old.Tag
				}
				// Taking an asset back from a person returns it to the stock.
				if old.AssignedTo != "" && a.AssignedTo == "" && a.Status == "in_use" {
					a.Status = "in_stock"
				}
				args[2] = a.Status
				_, err = tx.Exec(ctx, `UPDATE assets SET tag = $2, name = $3, category = $4, status = $5, manufacturer = $6, model = $7, serial = $8,
						assigned_to = $9, location = $10, supplier = $11, purchase_date = $12, cost = $13, warranty_end = $14, ci_id = $15, notes = $16, updated_at = $17
					WHERE id = $1`, append([]any{a.ID, a.Tag}, args...)...)
			}
		}
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23503" {
				return ValidationError{Msg: "il configuration item collegato non esiste"}
			}
			if errors.As(err, &pe) && pe.Code == "23505" && strings.Contains(pe.ConstraintName, "serial") {
				return ValidationError{Msg: "esiste già un asset con questo numero di serie"}
			}
			return uniqueViolation(err, "esiste già un asset con questo codice")
		}
		if created {
			if err := event("created", "Registrato · "+assetStatusLabel[a.Status]); err != nil {
				return err
			}
			if a.AssignedTo != "" {
				if err := event("assigned", "Assegnato a "+a.AssignedTo); err != nil {
					return err
				}
			}
		} else {
			if old.AssignedTo != a.AssignedTo {
				var err error
				switch {
				case a.AssignedTo == "":
					err = event("returned", "Restituito da "+old.AssignedTo)
				case old.AssignedTo == "":
					err = event("assigned", "Assegnato a "+a.AssignedTo)
				default:
					err = event("assigned", "Passato da "+old.AssignedTo+" a "+a.AssignedTo)
				}
				if err != nil {
					return err
				}
			}
			if old.Status != a.Status {
				if err := event("status", assetStatusLabel[old.Status]+" → "+assetStatusLabel[a.Status]); err != nil {
					return err
				}
			}
			if old.Location != a.Location && a.Location != "" {
				if err := event("moved", "Spostato in "+a.Location); err != nil {
					return err
				}
			}
			if old.WarrantyEnd != a.WarrantyEnd && a.WarrantyEnd != "" {
				if err := event("warranty", "Garanzia fino al "+a.WarrantyEnd); err != nil {
					return err
				}
			}
		}
		action := "asset.updated"
		if created {
			action = "asset.created"
		}
		return db.Audit(ctx, tx, tenantID, actor, action, "asset", a.ID, map[string]any{"tag": a.Tag, "status": a.Status, "assignedTo": a.AssignedTo})
	})
	if err != nil {
		return AssetDetail{}, err
	}
	return s.GetAsset(ctx, tenantID, a.ID)
}

// coalesceTag gives a new asset a temporary unique tag until its number is known.
func coalesceTag(tag string) string {
	if tag != "" {
		return tag
	}
	return "PENDING-" + fmt.Sprint(time.Now().UnixNano())
}

// DeleteAsset removes an asset registered by mistake; real assets are
// retired or disposed instead, so their history stays.
func (s *Service) DeleteAsset(ctx context.Context, tenantID, actor, id string) error {
	if !ticket.LooksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var tag string
		err := tx.QueryRow(ctx, `DELETE FROM assets WHERE id = $1 RETURNING tag`, id).Scan(&tag)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "asset.deleted", "asset", id, map[string]string{"tag": tag})
	})
}

// AssetsOf lists the assets assigned to a person (by name or email).
func (s *Service) AssetsOf(ctx context.Context, tenantID string, who ...string) ([]AssetRef, error) {
	names := []string{}
	for _, w := range who {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			names = append(names, w)
		}
	}
	if len(names) == 0 {
		return []AssetRef{}, nil
	}
	var out []AssetRef
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		out, err = assetRefsTx(ctx, tx, `WHERE lower(a.assigned_to) = ANY($1) AND a.status NOT IN ('retired', 'disposed')`, names)
		return err
	})
	return out, err
}
