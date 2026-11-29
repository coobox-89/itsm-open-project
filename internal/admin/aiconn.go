package admin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/secret"
)

// AIConnection is a provider connected by the tenant. The API key is never
// part of it: only the last four characters are shown.
type AIConnection struct {
	ID            string     `json:"id"`
	Provider      string     `json:"provider"`
	ProviderLabel string     `json:"providerLabel"`
	Label         string     `json:"label"`
	KeyHint       string     `json:"keyHint"`
	HasKey        bool       `json:"hasKey"`
	BaseURL       string     `json:"baseUrl"`
	Model         string     `json:"model"`
	Active        bool       `json:"active"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	LastTestAt    *time.Time `json:"lastTestAt"`
	LastTestOK    *bool      `json:"lastTestOk"`
	LastTestMsg   string     `json:"lastTestMsg"`
}

// AIConnectionInput creates or edits a connection. On edit an empty APIKey
// keeps the stored key; ClearKey removes it.
type AIConnectionInput struct {
	Provider string `json:"provider"`
	Label    string `json:"label"`
	APIKey   string `json:"apiKey"`
	ClearKey bool   `json:"clearKey"`
	BaseURL  string `json:"baseUrl"`
	Model    string `json:"model"`
	Active   bool   `json:"active"`
}

// AITestResult is the outcome of a connection test.
type AITestResult struct {
	OK         bool         `json:"ok"`
	Message    string       `json:"message"`
	LatencyMS  int64        `json:"latencyMs"`
	Connection AIConnection `json:"connection"`
}

const aiCols = `id, provider, label, api_key_hint, api_key_enc IS NOT NULL, base_url, model, active,
	created_at, updated_at, last_test_at, last_test_ok, last_test_msg`

func scanAI(row pgx.Row) (AIConnection, error) {
	var c AIConnection
	err := row.Scan(&c.ID, &c.Provider, &c.Label, &c.KeyHint, &c.HasKey, &c.BaseURL, &c.Model, &c.Active,
		&c.CreatedAt, &c.UpdatedAt, &c.LastTestAt, &c.LastTestOK, &c.LastTestMsg)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	if info, ok := ai.Lookup(c.Provider); ok {
		c.ProviderLabel = info.Label
	} else {
		c.ProviderLabel = c.Provider
	}
	return c, err
}

// AIConnections lists the tenant's provider connections, the active one first.
func (s *Service) AIConnections(ctx context.Context, tenantID string) ([]AIConnection, error) {
	out := []AIConnection{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+aiCols+` FROM ai_connections ORDER BY active DESC, created_at`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanAI(rows)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// SaveAIConnection creates (id == "") or updates a connection. The key is
// encrypted before it reaches the database and never written to the audit log.
func (s *Service) SaveAIConnection(ctx context.Context, tenantID, actor, id string, in AIConnectionInput) (AIConnection, error) {
	if id != "" && !looksLikeUUID(id) {
		return AIConnection{}, ErrNotFound
	}
	in.Label = strings.TrimSpace(in.Label)
	in.Model = strings.TrimSpace(in.Model)
	in.APIKey = strings.TrimSpace(in.APIKey)
	info, ok := ai.Lookup(in.Provider)
	if !ok {
		return AIConnection{}, ValidationError{"provider non supportato"}
	}
	in.Provider = info.ID
	if in.Label == "" {
		in.Label = info.Label
	}
	if len(in.Label) > 80 {
		return AIConnection{}, ValidationError{"il nome può avere al massimo 80 caratteri"}
	}
	if !ai.ValidModel(in.Model) {
		return AIConnection{}, ValidationError{"indica un modello valido, per esempio " + info.Suggestions[0]}
	}
	if len(in.APIKey) > 1000 || strings.ContainsAny(in.APIKey, " \n\t") {
		return AIConnection{}, ValidationError{"la chiave API non è valida"}
	}
	base := ""
	if strings.TrimSpace(in.BaseURL) != "" || info.RequiresBaseURL {
		if strings.TrimSpace(in.BaseURL) == "" {
			return AIConnection{}, ValidationError{"indica l'indirizzo del server"}
		}
		b, err := ai.ValidateBaseURL(in.BaseURL, s.AllowPrivateAI)
		if err != nil {
			return AIConnection{}, ValidationError{err.Error()}
		}
		base = b
	}
	var enc *string
	if in.APIKey != "" {
		if s.Secrets == nil {
			return AIConnection{}, ValidationError{secret.ErrUnavailable.Error()}
		}
		v, err := s.Secrets.Seal(in.APIKey, tenantID)
		if err != nil {
			return AIConnection{}, err
		}
		enc = &v
	}

	var out AIConnection
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if in.Active {
			if _, err := tx.Exec(ctx, `UPDATE ai_connections SET active = false WHERE active AND id::text <> $1`, id); err != nil {
				return err
			}
		}
		var row pgx.Row
		action := "ai.connection.updated"
		if id == "" {
			if info.RequiresKey && enc == nil {
				return ValidationError{info.Label + " richiede una chiave API"}
			}
			action = "ai.connection.created"
			row = tx.QueryRow(ctx, `INSERT INTO ai_connections (tenant_id, provider, label, api_key_enc, api_key_hint, base_url, model, active)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+aiCols,
				tenantID, in.Provider, in.Label, enc, hintOf(in.APIKey), base, in.Model, in.Active)
		} else {
			cur, err := scanAI(tx.QueryRow(ctx, `SELECT `+aiCols+` FROM ai_connections WHERE id = $1`, id))
			if err != nil {
				return err
			}
			keepKey := enc == nil && !in.ClearKey && cur.Provider == in.Provider
			if info.RequiresKey && enc == nil && !keepKey {
				return ValidationError{info.Label + " richiede una chiave API"}
			}
			row = tx.QueryRow(ctx, `UPDATE ai_connections SET provider = $2, label = $3,
					api_key_enc = CASE WHEN $8 THEN api_key_enc ELSE $4 END,
					api_key_hint = CASE WHEN $8 THEN api_key_hint ELSE $5 END,
					base_url = $6, model = $7, active = $9, updated_at = now(),
					last_test_at = NULL, last_test_ok = NULL, last_test_msg = ''
				WHERE id = $1 RETURNING `+aiCols,
				id, in.Provider, in.Label, enc, hintOf(in.APIKey), base, in.Model, keepKey, in.Active)
		}
		c, err := scanAI(row)
		if err != nil {
			return err
		}
		out = c
		return db.Audit(ctx, tx, tenantID, actor, action, "ai_connection", c.ID, map[string]any{
			"provider": c.Provider, "label": c.Label, "model": c.Model, "baseUrl": c.BaseURL,
			"active": c.Active, "keyChanged": enc != nil || in.ClearKey,
		})
	})
	return out, err
}

func hintOf(key string) string {
	if key == "" {
		return ""
	}
	return secret.Hint(key)
}

// ActivateAIConnection makes id the provider in use; "" goes back to the
// installation default (local rules when none is configured).
func (s *Service) ActivateAIConnection(ctx context.Context, tenantID, actor, id string) error {
	if id != "" && !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE ai_connections SET active = false WHERE active`); err != nil {
			return err
		}
		if id != "" {
			tag, err := tx.Exec(ctx, `UPDATE ai_connections SET active = true WHERE id = $1`, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return ErrNotFound
			}
		}
		return db.Audit(ctx, tx, tenantID, actor, "ai.connection.activated", "ai_connection", id, map[string]any{"id": id})
	})
}

// DeleteAIConnection removes a connection and its encrypted key.
func (s *Service) DeleteAIConnection(ctx context.Context, tenantID, actor, id string) error {
	if !looksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var provider string
		err := tx.QueryRow(ctx, `DELETE FROM ai_connections WHERE id = $1 RETURNING provider`, id).Scan(&provider)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "ai.connection.deleted", "ai_connection", id, map[string]any{"provider": provider})
	})
}

// provider builds the provider for one stored connection, decrypting its key.
func (s *Service) provider(ctx context.Context, tx pgx.Tx, tenantID, where string, args ...any) (ai.Provider, string, error) {
	var id, provider, base, model string
	var enc *string
	err := tx.QueryRow(ctx, `SELECT id, provider, api_key_enc, base_url, model FROM ai_connections WHERE `+where, args...).
		Scan(&id, &provider, &enc, &base, &model)
	if err != nil {
		return nil, "", err
	}
	key := ""
	if enc != nil {
		if key, err = s.Secrets.Open(*enc, tenantID); err != nil {
			return nil, id, err
		}
	}
	p, err := ai.Build(provider, base, key, model, ai.SafeClient(s.AllowPrivateAI, 45*time.Second))
	return p, id, err
}

// ActiveAIProvider returns the tenant's provider in use, or nil when the
// tenant has not activated one.
func (s *Service) ActiveAIProvider(ctx context.Context, tenantID string) (ai.Provider, error) {
	var p ai.Provider
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		p, _, err = s.provider(ctx, tx, tenantID, `active`)
		if errors.Is(err, pgx.ErrNoRows) {
			p = nil
			return nil
		}
		return err
	})
	return p, err
}

// TestAIConnection sends a minimal request to the provider and records the outcome.
func (s *Service) TestAIConnection(ctx context.Context, tenantID, id string) (AITestResult, error) {
	if !looksLikeUUID(id) {
		return AITestResult{}, ErrNotFound
	}
	var p ai.Provider
	res := AITestResult{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var err error
		p, _, err = s.provider(ctx, tx, tenantID, `id = $1`, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if errors.Is(err, secret.ErrUndecryptable) || errors.Is(err, secret.ErrUnavailable) {
			res.Message = err.Error()
			return nil
		}
		return err
	})
	if err != nil {
		return res, err
	}
	if p != nil {
		tctx, cancel := context.WithTimeout(ctx, 25*time.Second)
		start := time.Now()
		_, cerr := p.Complete(tctx, "Rispondi solo con la parola OK.", "Verifica di connessione.")
		cancel()
		res.LatencyMS = time.Since(start).Milliseconds()
		res.OK = cerr == nil
		if res.OK {
			res.Message = "connessione riuscita"
		} else {
			res.Message = ai.Explain(cerr)
		}
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		c, err := scanAI(tx.QueryRow(ctx, `UPDATE ai_connections SET last_test_at = now(), last_test_ok = $2, last_test_msg = $3
			WHERE id = $1 RETURNING `+aiCols, id, res.OK, res.Message))
		res.Connection = c
		return err
	})
	return res, err
}
