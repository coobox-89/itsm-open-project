package ticket

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/coobox-89/itsm-open-project/internal/ai"
	"github.com/coobox-89/itsm-open-project/internal/db"
)

// The assistant beyond the suggestion: writing tools, a summary of the
// conversation, free instructions from a workflow, and similar tickets.

// Gateway returns the AI gateway of the tenant: its own connection, or the
// installation default.
func (s *Service) Gateway(ctx context.Context, tenantID string) *ai.Gateway {
	gw := s.AI
	if gw == nil {
		gw = ai.NewGateway(nil)
	}
	if s.Provider != nil {
		p, err := s.Provider(ctx, tenantID)
		switch {
		case err != nil:
			slog.Warn("tenant AI provider unavailable, using the installation default", "tenant", tenantID, "err", err)
		case p != nil:
			gw = ai.NewGateway(p)
		}
	}
	return gw
}

// LogAI records an AI interaction in the decision log of the tenant.
func (s *Service) LogAI(ctx context.Context, tenantID, ticketID, feature string, meta ai.Meta, output any) (string, error) {
	out, err := json.Marshal(output)
	if err != nil {
		return "", err
	}
	var tid *string
	if looksLikeUUID(ticketID) {
		tid = &ticketID
	}
	var id string
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `INSERT INTO ai_interactions
			(tenant_id, ticket_id, feature, provider, model, prompt_version, redacted_input, redactions, output, fallback, latency_ms)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id`,
			tenantID, tid, feature, meta.Provider, meta.Model, meta.PromptVersion, meta.RedactedInput, meta.Redactions, out, meta.Fallback, meta.LatencyMS).Scan(&id)
	})
	return id, err
}

// Rewrite applies a writing tool (improve, fix, shorter, a translation...)
// to a text being written on a ticket.
func (s *Service) Rewrite(ctx context.Context, tenantID, id, action, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 8000 {
		return "", ValidationError{"scrivi prima il testo (massimo 8.000 caratteri)"}
	}
	if _, ok := ai.Rewrites[action]; !ok {
		return "", ValidationError{"strumento di scrittura sconosciuto"}
	}
	out, meta, err := s.Gateway(ctx, tenantID).Rewrite(ctx, action, text)
	if err != nil {
		return "", ValidationError{err.Error()}
	}
	if _, err := s.LogAI(ctx, tenantID, id, "ticket.rewrite", meta, map[string]string{"action": action, "text": out}); err != nil {
		return "", err
	}
	return out, nil
}

// SummaryVersion identifies the prompt of the conversation summary.
const SummaryVersion = "ticket-summary/2026-12-04"

// Summarize sums up the whole ticket: the problem, what was done, what is
// left to do. It is meant for a colleague who takes over.
func (s *Service) Summarize(ctx context.Context, tenantID, id string) (string, error) {
	t, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return "", err
	}
	system := `Sei l'assistente di un service desk IT italiano. Riassumi il ticket per un collega che lo prende in carico,
in italiano, in al massimo 6 righe: il problema, cosa è già stato fatto, a che punto è, cosa resta da fare.
Non inventare nulla che non sia nel ticket.`
	out, meta, err := s.Gateway(ctx, tenantID).Ask(ctx, SummaryVersion, system, Transcript(t, 12000))
	if err != nil {
		return "", ValidationError{err.Error()}
	}
	if _, err := s.LogAI(ctx, tenantID, t.ID, "ticket.summary", meta, map[string]string{"summary": out}); err != nil {
		return "", err
	}
	return out, nil
}

// Transcript is the ticket as text for a model: fields, description and
// the messages, newest last, cut to max bytes from the start.
func Transcript(t Ticket, max int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Ticket %s (%s), priorità P%d, categoria %s, fase %s\nRichiedente: %s\nAssegnatario: %s\nOggetto: %s\nDescrizione:\n%s\n",
		t.Key, typeLabel[t.Type], t.Priority, t.Category, t.Stage, t.Requester, firstNonEmpty(t.Assignee, "nessuno"), t.Title, t.Description)
	for _, c := range t.Comments {
		kind := "Risposta"
		if c.Kind == "note" {
			kind = "Nota interna"
		}
		fmt.Fprintf(&b, "\n[%s di %s, %s]\n%s\n", kind, c.Author, c.CreatedAt.Format("02/01 15:04"), c.Body)
	}
	out := b.String()
	if len(out) > max {
		out = "…" + out[len(out)-max:]
	}
	return out
}

func firstNonEmpty(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}

// Similar is a ticket that looks like another one.
type Similar struct {
	ID         string     `json:"id"`
	Key        string     `json:"key"`
	Title      string     `json:"title"`
	Status     string     `json:"status"`
	Resolution string     `json:"resolution,omitempty"`
	ResolvedAt *time.Time `json:"resolvedAt,omitempty"`
	Score      float64    `json:"score"`
}

// SimilarResult says how the similar tickets were found.
type SimilarResult struct {
	Items []Similar `json:"items"`
	// Method is "semantic" (embeddings) or "text" (full-text index).
	Method string `json:"method"`
}

var embeddingsTable struct {
	once sync.Once
	ok   bool
}

// hasEmbeddings reports whether the database keeps ticket embeddings
// (the pgvector extension could be installed).
func (s *Service) hasEmbeddings(ctx context.Context) bool {
	embeddingsTable.once.Do(func() {
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT to_regclass('public.ticket_embeddings') IS NOT NULL`).Scan(&ok); err == nil {
			embeddingsTable.ok = ok
		}
	})
	return embeddingsTable.ok
}

// SimilarTickets finds the tickets most like this one, resolved ones
// first among equals: semantic search when embeddings exist, full text
// otherwise.
func (s *Service) SimilarTickets(ctx context.Context, tenantID, id string, limit int) (SimilarResult, error) {
	if limit < 1 || limit > 20 {
		limit = 5
	}
	t, err := s.Get(ctx, tenantID, id)
	if err != nil {
		return SimilarResult{}, err
	}
	res := SimilarResult{Items: []Similar{}, Method: "text"}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		scanSimilar := func(rows pgx.Rows) ([]Similar, error) {
			return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Similar, error) {
				var x Similar
				var n int64
				var typ string
				err := r.Scan(&x.ID, &typ, &n, &x.Title, &x.Status, &x.Resolution, &x.ResolvedAt, &x.Score)
				x.Key = typePrefix[typ] + "-" + strconv.FormatInt(n, 10)
				return x, err
			})
		}
		const cols = `t.id, t.type, t.number, t.title, t.status, coalesce(t.fields->>'resolution', ''), t.resolved_at`
		if s.hasEmbeddings(ctx) {
			rows, err := tx.Query(ctx, `SELECT `+cols+`, 1 - (e.embedding <=> q.embedding) AS score
				FROM ticket_embeddings q
				JOIN ticket_embeddings e ON e.model = q.model AND e.ticket_id <> q.ticket_id AND vector_dims(e.embedding) = vector_dims(q.embedding)
				JOIN tickets t ON t.id = e.ticket_id
				WHERE q.ticket_id = $1 AND t.merged_into = ''
				ORDER BY e.embedding <=> q.embedding LIMIT $2`, t.ID, limit)
			if err != nil {
				return err
			}
			list, err := scanSimilar(rows)
			if err != nil {
				return err
			}
			if len(list) > 0 {
				res.Items, res.Method = filterScore(list, 0.55), "semantic"
				return nil
			}
		}
		// The ticket's own words, as an OR query over the full-text index.
		rows, err := tx.Query(ctx, `WITH q AS (
				SELECT string_agg(quote_literal(lexeme), ' | ')::tsquery AS q FROM (
					SELECT lexeme FROM unnest((SELECT search FROM tickets WHERE id = $1))
					WHERE length(lexeme) > 2 ORDER BY array_length(positions, 1) DESC NULLS LAST LIMIT 40) w)
			SELECT `+cols+`, ts_rank_cd(t.search, q.q, 32) AS score
			FROM tickets t, q
			WHERE q.q IS NOT NULL AND t.id <> $1 AND t.merged_into = '' AND t.search @@ q.q
			ORDER BY score DESC, (t.status IN ('resolved', 'closed')) DESC, t.created_at DESC LIMIT $2`, t.ID, limit)
		if err != nil {
			return err
		}
		list, err := scanSimilar(rows)
		res.Items = filterScore(list, 0.05)
		return err
	})
	return res, err
}

func filterScore(list []Similar, min float64) []Similar {
	out := []Similar{}
	for _, x := range list {
		if x.Score >= min {
			out = append(out, x)
		}
	}
	return out
}

// EmbedPending computes the embeddings of up to 25 tickets that have none,
// or whose title or description changed. It does nothing without pgvector
// or without a provider that computes embeddings.
func (s *Service) EmbedPending(ctx context.Context, tenantID string) (int, error) {
	if !s.hasEmbeddings(ctx) {
		return 0, nil
	}
	emb := s.Gateway(ctx, tenantID).Embedder()
	if emb == nil {
		return 0, nil
	}
	type pending struct{ id, text, hash string }
	var todo []pending
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT t.id, t.title, t.description FROM tickets t
			LEFT JOIN ticket_embeddings e ON e.ticket_id = t.id
			WHERE t.merged_into = '' AND (e.ticket_id IS NULL OR e.source_hash <> md5(t.title || E'\n' || t.description))
			ORDER BY t.created_at DESC LIMIT 25`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, title, desc string
			if err := rows.Scan(&id, &title, &desc); err != nil {
				return err
			}
			text := title + "\n" + desc
			sum := md5hex(text)
			if len(text) > 6000 {
				text = text[:6000]
			}
			todo = append(todo, pending{id, text, sum})
		}
		return rows.Err()
	})
	if err != nil || len(todo) == 0 {
		return 0, err
	}
	texts := make([]string, len(todo))
	for i, p := range todo {
		texts[i] = p.text
	}
	// Embeddings go to the provider like any other prompt: an external one
	// receives the text with personal data masked.
	if s.Gateway(ctx, tenantID).External() {
		rd := ai.NewRedactor()
		for i := range texts {
			texts[i] = rd.Redact(texts[i]).Text
		}
	}
	ctx2, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	vecs, model, err := emb.Embed(ctx2, texts)
	if err != nil {
		return 0, fmt.Errorf("embedding: %s", ai.Explain(err))
	}
	err = db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		for i, p := range todo {
			if len(vecs[i]) == 0 {
				continue
			}
			if _, err := tx.Exec(ctx, `INSERT INTO ticket_embeddings (ticket_id, tenant_id, model, source_hash, embedding, updated_at)
				VALUES ($1, $2, $3, $4, $5::text::vector, now())
				ON CONFLICT (ticket_id) DO UPDATE SET model = EXCLUDED.model, source_hash = EXCLUDED.source_hash, embedding = EXCLUDED.embedding, updated_at = now()`,
				p.id, tenantID, model, p.hash, vectorLiteral(vecs[i])); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(todo), nil
}

func vectorLiteral(v []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(x), 'g', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// md5hex matches md5() of PostgreSQL, to notice changed texts.
func md5hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}
