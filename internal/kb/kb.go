// Package kb implements the knowledge base: articles written by the service
// desk, searched in Italian, versioned, rated by readers and suggested on
// tickets and while a requester opens one.
package kb

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/coobox-89/itsm-open-project/internal/cmdb"
	"github.com/coobox-89/itsm-open-project/internal/db"
	"github.com/coobox-89/itsm-open-project/internal/ticket"
)

// ErrNotFound and ValidationError are the ticket package's ones, so the
// API maps them the same way.
var ErrNotFound = ticket.ErrNotFound

// ValidationError is a client error with a message safe to show.
type ValidationError = ticket.ValidationError

// Service stores the articles.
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

// Article statuses and audiences.
var (
	Statuses  = []string{"draft", "published", "archived"}
	Audiences = []string{"internal", "public"}
)

// Article is a knowledge base article.
type Article struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Summary     string     `json:"summary"`
	Body        string     `json:"body"`
	Category    string     `json:"category"`
	Tags        []string   `json:"tags"`
	Status      string     `json:"status"`
	Audience    string     `json:"audience"`
	ReviewAt    string     `json:"reviewAt"` // YYYY-MM-DD or empty
	Author      string     `json:"author"`
	Version     int        `json:"version"`
	Views       int        `json:"views"`
	Helpful     int        `json:"helpful"`
	NotHelpful  int        `json:"notHelpful"`
	Tickets     int        `json:"tickets"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	// Score is the relevance of a search or suggestion.
	Score float64 `json:"score,omitempty"`
	// TicketID links a new article to the ticket it was written from.
	TicketID string `json:"ticketId,omitempty"`
}

// Version is a saved version of an article.
type Version struct {
	Version int       `json:"version"`
	Title   string    `json:"title"`
	Author  string    `json:"author"`
	At      time.Time `json:"at"`
}

// Detail is an article with its versions, tickets and the reader's vote.
type Detail struct {
	Article
	Versions []Version        `json:"versions"`
	Linked   []cmdb.TicketRef `json:"linkedTickets"`
	// MyVote is the reader's vote: "helpful", "not_helpful" or empty.
	MyVote string `json:"myVote"`
}

// Query filters the list of articles.
type Query struct {
	Q        string
	Status   string
	Category string
	// Public limits the list to the published articles for requesters.
	Public bool
	// Review lists the published articles whose review date has passed.
	Review bool
	Limit  int
	Offset int
}

// Counts summarise the knowledge base.
type Counts struct {
	Draft     int `json:"draft"`
	Published int `json:"published"`
	Archived  int `json:"archived"`
	Review    int `json:"review"`
}

// Page is one page of articles.
type Page struct {
	Items  []Article `json:"items"`
	Total  int       `json:"total"`
	Counts Counts    `json:"counts"`
}

func validIn(v string, set []string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

const columns = `a.id, a.number, a.title, a.summary, a.body, a.category, a.tags, a.status, a.audience, coalesce(to_char(a.review_at, 'YYYY-MM-DD'), ''),
	a.author, a.version, a.views, a.helpful, a.not_helpful, (SELECT count(*) FROM ticket_articles l WHERE l.article_id = a.id),
	a.created_at, a.updated_at, a.published_at`

func scan(row pgx.Row, extra ...any) (Article, error) {
	var a Article
	var n int64
	err := row.Scan(append([]any{&a.ID, &n, &a.Title, &a.Summary, &a.Body, &a.Category, &a.Tags, &a.Status, &a.Audience, &a.ReviewAt,
		&a.Author, &a.Version, &a.Views, &a.Helpful, &a.NotHelpful, &a.Tickets, &a.CreatedAt, &a.UpdatedAt, &a.PublishedAt}, extra...)...)
	a.Key = fmt.Sprintf("KB-%d", n)
	if a.Tags == nil {
		a.Tags = []string{}
	}
	return a, err
}

// List returns one page of articles: by relevance when searching, the most
// recently updated first otherwise.
func (s *Service) List(ctx context.Context, tenantID string, q Query) (Page, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 30
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	page := Page{Items: []Article{}}
	where, args := []string{"true"}, []any{}
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "$?", "$"+strconv.Itoa(len(args))))
	}
	if q.Public {
		where = append(where, "a.status = 'published' AND a.audience = 'public'")
	}
	countWhere, countArgs := strings.Join(where, " AND "), append([]any{}, args...)
	rank := "0::float8"
	if t := strings.TrimSpace(q.Q); t != "" {
		args = append(args, t, "%"+strings.ToLower(t)+"%")
		n := strconv.Itoa(len(args) - 1)
		like := strconv.Itoa(len(args))
		where = append(where, "(a.search @@ websearch_to_tsquery('italian', $"+n+") OR lower(a.title) LIKE $"+like+" OR $"+n+" = ANY(a.tags) OR upper($"+n+") = 'KB-' || a.number)")
		rank = "ts_rank_cd(a.search, websearch_to_tsquery('italian', $" + n + "))::float8 + CASE WHEN lower(a.title) LIKE $" + like + " THEN 1 ELSE 0 END"
	}
	if q.Status != "" {
		add("a.status = $?", q.Status)
	}
	if q.Category != "" {
		add("a.category = $?", q.Category)
	}
	if q.Review {
		where = append(where, "a.status = 'published' AND a.review_at <= current_date")
	}
	cond := strings.Join(where, " AND ")
	order := "a.updated_at DESC"
	if q.Q != "" {
		order = "score DESC, a.updated_at DESC"
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		c := &page.Counts
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE status = 'draft'), count(*) FILTER (WHERE status = 'published'),
				count(*) FILTER (WHERE status = 'archived'), count(*) FILTER (WHERE status = 'published' AND review_at <= current_date)
			FROM kb_articles a WHERE `+countWhere, countArgs...).Scan(&c.Draft, &c.Published, &c.Archived, &c.Review); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM kb_articles a WHERE `+cond, args...).Scan(&page.Total); err != nil {
			return err
		}
		args = append(args, q.Limit, q.Offset)
		rows, err := tx.Query(ctx, `SELECT `+columns+`, `+rank+` AS score FROM kb_articles a WHERE `+cond+`
			ORDER BY `+order+` LIMIT $`+strconv.Itoa(len(args)-1)+` OFFSET $`+strconv.Itoa(len(args)), args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var score float64
			a, err := scan(rows, &score)
			if err != nil {
				return err
			}
			a.Score = score
			if q.Public || q.Q != "" {
				a.Body = "" // lists show the summary; the article page loads the text
			}
			page.Items = append(page.Items, a)
		}
		return rows.Err()
	})
	return page, err
}

// Get returns an article for a reader. Requesters (public) see only the
// published public articles. Reading a published article counts a view.
func (s *Service) Get(ctx context.Context, tenantID, id, reader string, public bool) (Detail, error) {
	var d Detail
	if !ticket.LooksLikeUUID(id) {
		return d, ErrNotFound
	}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		a, err := scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM kb_articles a WHERE a.id = $1`, id))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && public && (a.Status != "published" || a.Audience != "public")) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if a.Status == "published" {
			if _, err := tx.Exec(ctx, `UPDATE kb_articles SET views = views + 1 WHERE id = $1`, id); err != nil {
				return err
			}
			a.Views++
		}
		d.Article = a
		var helpful *bool
		err = tx.QueryRow(ctx, `SELECT helpful FROM kb_votes WHERE article_id = $1 AND voter = $2`, id, strings.ToLower(reader)).Scan(&helpful)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if helpful != nil {
			d.MyVote = map[bool]string{true: "helpful", false: "not_helpful"}[*helpful]
		}
		d.Versions = []Version{}
		d.Linked = []cmdb.TicketRef{}
		if public {
			return nil
		}
		rows, err := tx.Query(ctx, `SELECT version, title, author, at FROM kb_article_versions WHERE article_id = $1 ORDER BY version DESC LIMIT 50`, id)
		if err != nil {
			return err
		}
		for rows.Next() {
			var v Version
			if err := rows.Scan(&v.Version, &v.Title, &v.Author, &v.At); err != nil {
				rows.Close()
				return err
			}
			d.Versions = append(d.Versions, v)
		}
		rows.Close()
		rows, err = tx.Query(ctx, `SELECT t.id, t.type, t.number, t.title, t.status, t.priority, t.requester, t.created_at, l.linked_by
			FROM ticket_articles l JOIN tickets t ON t.id = l.ticket_id WHERE l.article_id = $1 ORDER BY l.created_at DESC LIMIT 50`, id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var t cmdb.TicketRef
			var n int64
			if err := rows.Scan(&t.ID, &t.Type, &n, &t.Title, &t.Status, &t.Priority, &t.Requester, &t.CreatedAt, &t.LinkedBy); err != nil {
				return err
			}
			t.Key = ticket.KeyFor(t.Type, n)
			d.Linked = append(d.Linked, t)
		}
		return rows.Err()
	})
	return d, err
}

func (a *Article) normalize() error {
	a.Title = strings.TrimSpace(a.Title)
	a.Summary = strings.TrimSpace(a.Summary)
	a.Body = strings.TrimSpace(a.Body)
	a.Category = strings.TrimSpace(a.Category)
	a.ReviewAt = strings.TrimSpace(a.ReviewAt)
	if a.Title == "" || len(a.Title) > 200 {
		return ValidationError{Msg: "il titolo è obbligatorio (massimo 200 caratteri)"}
	}
	if len(a.Summary) > 600 {
		return ValidationError{Msg: "il riassunto è troppo lungo (massimo 600 caratteri)"}
	}
	if len(a.Body) > 100_000 {
		return ValidationError{Msg: "il testo è troppo lungo (massimo 100.000 caratteri)"}
	}
	if a.Status == "" {
		a.Status = "draft"
	}
	if !validIn(a.Status, Statuses) {
		return ValidationError{Msg: "stato non valido: draft, published o archived"}
	}
	if a.Audience == "" {
		a.Audience = "internal"
	}
	if !validIn(a.Audience, Audiences) {
		return ValidationError{Msg: "visibilità non valida: internal o public"}
	}
	if a.Status == "published" && len([]rune(a.Body)) < 20 {
		return ValidationError{Msg: "per pubblicare l'articolo scrivi almeno qualche riga di testo"}
	}
	if a.ReviewAt != "" {
		if _, err := time.Parse("2006-01-02", a.ReviewAt); err != nil {
			return ValidationError{Msg: "data di revisione non valida: usa AAAA-MM-GG"}
		}
	}
	seen := map[string]bool{}
	tags := []string{}
	for _, t := range a.Tags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" || seen[t] {
			continue
		}
		if len(t) > 40 {
			return ValidationError{Msg: "etichetta troppo lunga: " + t}
		}
		seen[t] = true
		tags = append(tags, t)
	}
	if len(tags) > 15 {
		return ValidationError{Msg: "massimo 15 etichette per articolo"}
	}
	a.Tags = tags
	return nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Save creates (empty ID) or updates an article. Every change of the text
// saves a new version; publishing stamps the publication date once.
func (s *Service) Save(ctx context.Context, tenantID, actor string, a Article) (Detail, error) {
	if err := a.normalize(); err != nil {
		return Detail{}, err
	}
	created := a.ID == ""
	now := s.now()
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var published any
		if a.Status == "published" {
			published = now
		}
		if created {
			if err := tx.QueryRow(ctx, `INSERT INTO kb_articles (tenant_id, title, summary, body, category, tags, status, audience, review_at, author, created_at, updated_at, published_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11, $12) RETURNING id`,
				tenantID, a.Title, a.Summary, a.Body, a.Category, a.Tags, a.Status, a.Audience, nullable(a.ReviewAt), actor, now, published).Scan(&a.ID); err != nil {
				return err
			}
			a.Version = 1
		} else {
			if !ticket.LooksLikeUUID(a.ID) {
				return ErrNotFound
			}
			var title, summary, body string
			err := tx.QueryRow(ctx, `SELECT title, summary, body, version FROM kb_articles WHERE id = $1 FOR UPDATE`, a.ID).Scan(&title, &summary, &body, &a.Version)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			changed := title != a.Title || summary != a.Summary || body != a.Body
			if changed {
				a.Version++
			}
			if _, err := tx.Exec(ctx, `UPDATE kb_articles SET title = $2, summary = $3, body = $4, category = $5, tags = $6, status = $7, audience = $8,
					review_at = $9, version = $10, updated_at = $11, published_at = coalesce(published_at, $12) WHERE id = $1`,
				a.ID, a.Title, a.Summary, a.Body, a.Category, a.Tags, a.Status, a.Audience, nullable(a.ReviewAt), a.Version, now, published); err != nil {
				return err
			}
			if !changed {
				return db.Audit(ctx, tx, tenantID, actor, "kb.updated", "kb_article", a.ID, map[string]any{"status": a.Status, "audience": a.Audience})
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO kb_article_versions (tenant_id, article_id, version, title, summary, body, author, at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			tenantID, a.ID, a.Version, a.Title, a.Summary, a.Body, actor, now); err != nil {
			return err
		}
		if created && a.TicketID != "" {
			if err := linkTx(ctx, tx, tenantID, actor, a.TicketID, a.ID); err != nil {
				return err
			}
		}
		action := "kb.updated"
		if created {
			action = "kb.created"
		}
		return db.Audit(ctx, tx, tenantID, actor, action, "kb_article", a.ID, map[string]any{"title": a.Title, "status": a.Status, "version": a.Version})
	})
	if err != nil {
		return Detail{}, err
	}
	return s.Get(ctx, tenantID, a.ID, actor, false)
}

// Delete removes an article.
func (s *Service) Delete(ctx context.Context, tenantID, actor, id string) error {
	if !ticket.LooksLikeUUID(id) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var title string
		err := tx.QueryRow(ctx, `DELETE FROM kb_articles WHERE id = $1 RETURNING title`, id).Scan(&title)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return db.Audit(ctx, tx, tenantID, actor, "kb.deleted", "kb_article", id, map[string]string{"title": title})
	})
}

// Vote records whether the article helped the reader: one vote per person,
// which they can change.
func (s *Service) Vote(ctx context.Context, tenantID, voter, id string, helpful, public bool) (Article, error) {
	var a Article
	if !ticket.LooksLikeUUID(id) {
		return a, ErrNotFound
	}
	voter = strings.ToLower(strings.TrimSpace(voter))
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		var status, audience string
		err := tx.QueryRow(ctx, `SELECT status, audience FROM kb_articles WHERE id = $1 FOR UPDATE`, id).Scan(&status, &audience)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && public && (status != "published" || audience != "public")) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != "published" {
			return ValidationError{Msg: "si possono votare solo gli articoli pubblicati"}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO kb_votes (tenant_id, article_id, voter, helpful, at) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (article_id, voter) DO UPDATE SET helpful = EXCLUDED.helpful, at = EXCLUDED.at`, tenantID, id, voter, helpful, s.now()); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE kb_articles SET
				helpful = (SELECT count(*) FROM kb_votes WHERE article_id = $1 AND helpful),
				not_helpful = (SELECT count(*) FROM kb_votes WHERE article_id = $1 AND NOT helpful) WHERE id = $1`, id); err != nil {
			return err
		}
		a, err = scan(tx.QueryRow(ctx, `SELECT `+columns+` FROM kb_articles a WHERE a.id = $1`, id))
		return err
	})
	return a, err
}

var wordRe = regexp.MustCompile(`[\p{L}][\p{L}\p{N}]{2,}`)

// orQuery turns free text into a tsquery that matches any of its words, so
// a ticket description finds articles that share part of its vocabulary.
func orQuery(text string) string {
	seen := map[string]bool{}
	words := []string{}
	for _, w := range wordRe.FindAllString(strings.ToLower(text), -1) {
		if seen[w] || len(words) >= 40 {
			continue
		}
		seen[w] = true
		words = append(words, w)
	}
	return strings.Join(words, " | ")
}

// Suggest finds the published articles closest to a text (a ticket being
// opened or worked on). Public limits them to the articles for requesters.
// Articles of the same category rank higher.
func (s *Service) Suggest(ctx context.Context, tenantID, text, category string, public bool, exclude []string, limit int) ([]Article, error) {
	out := []Article{}
	q := orQuery(text)
	if q == "" {
		return out, nil
	}
	if limit <= 0 || limit > 10 {
		limit = 5
	}
	if exclude == nil {
		exclude = []string{}
	}
	cond := "a.status = 'published'"
	if public {
		cond += " AND a.audience = 'public'"
	}
	type cand struct {
		a    Article
		hits int
	}
	cands := []cand{}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		// hits counts the distinct words the article shares with the text:
		// one shared common word is not enough to suggest an article.
		rows, err := tx.Query(ctx, `WITH q AS (SELECT to_tsquery('italian', $1) AS q, tsvector_to_array(to_tsvector('italian', $5)) AS words)
			SELECT `+columns+`, ts_rank(a.search, q.q)::float8
				* CASE WHEN $2 <> '' AND a.category = $2 THEN 1.3 ELSE 1 END
				* (1 + least(a.helpful, 20) * 0.01) AS score,
				cardinality(ARRAY(SELECT unnest(tsvector_to_array(a.search)) INTERSECT SELECT unnest(q.words))) AS hits
			FROM kb_articles a, q WHERE `+cond+` AND a.search @@ q.q AND NOT (a.id::text = ANY($3))
			ORDER BY score DESC, a.helpful DESC LIMIT $4`, q, category, exclude, limit*3, text)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var score float64
			var hits int
			a, err := scan(rows, &score, &hits)
			if err != nil {
				return err
			}
			a.Score, a.Body = score, ""
			cands = append(cands, cand{a, hits})
		}
		return rows.Err()
	})
	if err != nil || len(cands) == 0 {
		return out, err
	}
	// Keep the articles close to the best one; short texts need one shared
	// word, longer ones at least two.
	minHits := 2
	if strings.Count(q, "|") < 3 {
		minHits = 1
	}
	top := cands[0].a.Score
	for _, c := range cands {
		if len(out) == limit {
			break
		}
		if c.hits >= minHits && c.a.Score >= top*0.4 {
			out = append(out, c.a)
		}
	}
	return out, err
}

// TicketKnowledge is what the knowledge base offers on a ticket.
type TicketKnowledge struct {
	Linked    []Article `json:"linked"`
	Suggested []Article `json:"suggested"`
}

// ForTicket returns the articles linked to a ticket and the ones that may
// solve it. Public limits both to the articles for requesters.
func (s *Service) ForTicket(ctx context.Context, tenantID string, t ticket.Ticket, public bool) (TicketKnowledge, error) {
	out := TicketKnowledge{Linked: []Article{}, Suggested: []Article{}}
	err := db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		cond := ""
		if public {
			cond = " AND a.status = 'published' AND a.audience = 'public'"
		}
		rows, err := tx.Query(ctx, `SELECT `+columns+` FROM ticket_articles l JOIN kb_articles a ON a.id = l.article_id
			WHERE l.ticket_id = $1`+cond+` ORDER BY l.created_at`, t.ID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scan(rows)
			if err != nil {
				return err
			}
			a.Body = ""
			out.Linked = append(out.Linked, a)
		}
		return rows.Err()
	})
	if err != nil {
		return out, err
	}
	exclude := []string{}
	for _, a := range out.Linked {
		exclude = append(exclude, a.ID)
	}
	text := t.Title + " " + t.Title + " " + t.Description + " " + t.Fields["symptoms"] + " " + t.Fields["service"]
	out.Suggested, err = s.Suggest(ctx, tenantID, text, t.Category, public, exclude, 4)
	return out, err
}

func linkTx(ctx context.Context, tx pgx.Tx, tenantID, actor, ticketID, articleID string) error {
	if !ticket.LooksLikeUUID(ticketID) {
		return ErrNotFound
	}
	var key string
	err := tx.QueryRow(ctx, `SELECT id FROM tickets WHERE id = $1`, ticketID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var title string
	err = tx.QueryRow(ctx, `SELECT title FROM kb_articles WHERE id = $1`, articleID).Scan(&title)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO ticket_articles (tenant_id, ticket_id, article_id, linked_by) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`,
		tenantID, ticketID, articleID, actor)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	return db.Audit(ctx, tx, tenantID, actor, "ticket.linked", "ticket", ticketID, map[string]string{"kind": "article", "target": title})
}

// Link links an article to a ticket.
func (s *Service) Link(ctx context.Context, tenantID, actor, ticketID, articleID string) error {
	if !ticket.LooksLikeUUID(articleID) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return linkTx(ctx, tx, tenantID, actor, ticketID, articleID)
	})
}

// Unlink removes the link between an article and a ticket.
func (s *Service) Unlink(ctx context.Context, tenantID, actor, ticketID, articleID string) error {
	if !ticket.LooksLikeUUID(ticketID) || !ticket.LooksLikeUUID(articleID) {
		return ErrNotFound
	}
	return db.InTenant(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM ticket_articles WHERE ticket_id = $1 AND article_id = $2`, ticketID, articleID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return db.Audit(ctx, tx, tenantID, actor, "ticket.unlinked", "ticket", ticketID, map[string]string{"kind": "article", "target": articleID})
	})
}
