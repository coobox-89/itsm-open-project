package ticket

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/coobox-89/itsm-open-project/internal/db"
)

// CustomField is a field of the tenant's own, shown in the ticket forms
// after the ITIL ones. Its values live with the others in the ticket's
// fields, under a key starting with x_.
type CustomField struct {
	ID      string   `json:"id"`
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Kind    string   `json:"kind"`
	Help    string   `json:"help"`
	Options []Option `json:"options"`
	// TicketTypes limits the field to some types; empty means all.
	TicketTypes []string  `json:"ticketTypes"`
	Position    int       `json:"position"`
	Active      bool      `json:"active"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// CustomKinds are the kinds a field of the tenant's own can have.
var CustomKinds = []string{KindText, KindTextarea, KindSelect, KindBool, KindNumber, KindDate}

var customKey = regexp.MustCompile(`^x_[a-z0-9_]{1,40}$`)

func (c CustomField) def() FieldDef {
	return FieldDef{Key: c.Key, Label: c.Label, Kind: c.Kind, Help: c.Help, Options: c.Options}
}

func (c CustomField) applies(typ string) bool {
	if len(c.TicketTypes) == 0 {
		return true
	}
	for _, t := range c.TicketTypes {
		if t == typ {
			return true
		}
	}
	return false
}

// customDefs returns the active fields of a ticket type as field
// definitions.
func customDefs(list []CustomField, typ string) []FieldDef {
	out := []FieldDef{}
	for _, c := range list {
		if c.Active && c.applies(typ) {
			out = append(out, c.def())
		}
	}
	return out
}

// withCustom adds the tenant's fields of the type to a workflow: to its
// fields and to the fields every stage shows, so the forms offer them
// wherever the ticket is.
func withCustom(w Workflow, list []CustomField, typ string) Workflow {
	defs := customDefs(list, typ)
	if len(defs) == 0 {
		return w
	}
	w.Fields = append(append([]FieldDef{}, w.Fields...), defs...)
	stages := make([]Stage, len(w.Stages))
	for i, st := range w.Stages {
		show := append([]string{}, st.Show...)
		for _, d := range defs {
			show = append(show, d.Key)
		}
		st.Show = show
		stages[i] = st
	}
	w.Stages = stages
	return w
}

// keyOf turns a label into a field key: "Codice cespite" → x_codice_cespite.
func keyOf(label string) string {
	var b strings.Builder
	under := false
	for _, r := range strings.ToLower(label) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			under = false
		case strings.ContainsRune("àáâä", r):
			b.WriteRune('a')
			under = false
		case strings.ContainsRune("èéêë", r):
			b.WriteRune('e')
			under = false
		case strings.ContainsRune("ìíîï", r):
			b.WriteRune('i')
			under = false
		case strings.ContainsRune("òóôö", r):
			b.WriteRune('o')
			under = false
		case strings.ContainsRune("ùúûü", r):
			b.WriteRune('u')
			under = false
		default:
			if !under && b.Len() > 0 {
				b.WriteRune('_')
				under = true
			}
		}
	}
	k := strings.Trim(b.String(), "_")
	if len(k) > 40 {
		k = strings.Trim(k[:40], "_")
	}
	return "x_" + k
}

func (c *CustomField) normalize() error {
	c.Label = strings.Join(strings.Fields(c.Label), " ")
	c.Help = strings.TrimSpace(c.Help)
	if c.Label == "" || len([]rune(c.Label)) > 80 {
		return ValidationError{"il nome del campo è obbligatorio (massimo 80 caratteri)"}
	}
	if len([]rune(c.Help)) > 200 {
		return ValidationError{"l'aiuto è troppo lungo (massimo 200 caratteri)"}
	}
	c.Key = strings.TrimSpace(c.Key)
	if c.Key == "" {
		c.Key = keyOf(c.Label)
	}
	if !customKey.MatchString(c.Key) {
		return ValidationError{"la chiave va scritta come x_nome (lettere minuscole, cifre e _)"}
	}
	ok := false
	for _, k := range CustomKinds {
		ok = ok || k == c.Kind
	}
	if !ok {
		return ValidationError{"tipo di campo non valido"}
	}
	opts := []Option{}
	if c.Kind == KindSelect {
		seen := map[string]bool{}
		for _, o := range c.Options {
			o.Label = strings.TrimSpace(o.Label)
			o.Value = strings.TrimSpace(o.Value)
			if o.Value == "" {
				o.Value = o.Label
			}
			if o.Label == "" {
				o.Label = o.Value
			}
			if o.Value == "" || seen[o.Value] {
				continue
			}
			if len([]rune(o.Value)) > 80 || len([]rune(o.Label)) > 120 {
				return ValidationError{"una scelta è troppo lunga"}
			}
			seen[o.Value] = true
			opts = append(opts, Option{Value: o.Value, Label: o.Label})
		}
		if len(opts) == 0 || len(opts) > 50 {
			return ValidationError{"un elenco ha da 1 a 50 scelte"}
		}
	}
	c.Options = opts
	types := []string{}
	for _, t := range c.TicketTypes {
		if typePrefix[t] == "" {
			return ValidationError{"tipo di ticket non valido"}
		}
		types = append(types, t)
	}
	c.TicketTypes = types
	if c.Position < 0 || c.Position > 1000 {
		c.Position = 0
	}
	return nil
}

func scanCustom(r pgx.CollectableRow) (CustomField, error) {
	var c CustomField
	var opts []byte
	if err := r.Scan(&c.ID, &c.Key, &c.Label, &c.Kind, &c.Help, &opts, &c.TicketTypes, &c.Position, &c.Active, &c.UpdatedAt); err != nil {
		return c, err
	}
	return c, json.Unmarshal(opts, &c.Options)
}

const customCols = `id, key, label, kind, help, options, ticket_types, position, active, updated_at`

func (s *Service) customFields(ctx context.Context, tenantID string, onlyActive bool) ([]CustomField, error) {
	out := []CustomField{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+customCols+` FROM custom_fields WHERE active OR NOT $1 ORDER BY position, lower(label)`, onlyActive)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, scanCustom)
		return err
	})
	return out, err
}

func (s *Service) activeCustomFields(ctx context.Context, tenantID string) ([]CustomField, error) {
	return s.customFields(ctx, tenantID, true)
}

// CustomFields lists all the tenant's own fields, also the switched off ones.
func (s *Service) CustomFields(ctx context.Context, tenantID string) ([]CustomField, error) {
	return s.customFields(ctx, tenantID, false)
}

// SaveCustomField creates (empty ID) or updates a field. The key of a field
// never changes, so the values already written keep their meaning.
func (s *Service) SaveCustomField(ctx context.Context, tenantID, actor string, c CustomField) (CustomField, error) {
	if err := c.normalize(); err != nil {
		return CustomField{}, err
	}
	opts, _ := json.Marshal(c.Options)
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		if c.ID == "" {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM custom_fields`).Scan(&n); err != nil {
				return err
			}
			if n >= 60 {
				return ValidationError{"al massimo 60 campi personalizzati"}
			}
			err = tx.QueryRow(ctx, `INSERT INTO custom_fields (tenant_id, key, label, kind, help, options, ticket_types, position, active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+customCols,
				tenantID, c.Key, c.Label, c.Kind, c.Help, opts, c.TicketTypes, c.Position, c.Active).Scan(&c.ID, &c.Key, &c.Label, &c.Kind, &c.Help, &opts, &c.TicketTypes, &c.Position, &c.Active, &c.UpdatedAt)
		} else {
			if !looksLikeUUID(c.ID) {
				return ErrNotFound
			}
			err = tx.QueryRow(ctx, `UPDATE custom_fields SET label = $2, kind = $3, help = $4, options = $5, ticket_types = $6, position = $7, active = $8, updated_at = now()
				WHERE id = $1 RETURNING key, updated_at`, c.ID, c.Label, c.Kind, c.Help, opts, c.TicketTypes, c.Position, c.Active).Scan(&c.Key, &c.UpdatedAt)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
		}
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				return ValidationError{"esiste già un campo con questa chiave"}
			}
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "custom_field.saved", "custom_field", c.ID, map[string]any{"key": c.Key, "label": c.Label, "kind": c.Kind, "active": c.Active})
	})
	return c, err
}

// DeleteCustomField removes a field from the forms; the values already
// written stay in the tickets' history of fields.
func (s *Service) DeleteCustomField(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var key string
		err := tx.QueryRow(ctx, `DELETE FROM custom_fields WHERE id = $1 RETURNING key`, id).Scan(&key)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "custom_field.deleted", "custom_field", id, map[string]string{"key": key})
	})
}
