// Package search finds notes by words (SQLite FTS5) and by meaning (local
// embeddings), and fuses both rankings.
package search

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"time"
	"unicode"

	"thynote/internal/llm"
	"thynote/internal/telemetry"
)

type Hit struct {
	NoteID    string  `json:"noteId"`
	Title     string  `json:"title"`
	Folder    string  `json:"folder"`
	Snippet   string  `json:"snippet"` // may contain \x02…\x03 highlight markers
	UpdatedAt int64   `json:"updatedAt"`
	Score     float64 `json:"score"`
	ByWords   bool    `json:"byWords"`
	ByMeaning bool    `json:"byMeaning"`
}

// Embedding is the active embedder. ID tags stored vectors ("ollama/nomic-embed-text").
// Some models expect task prefixes (nomic: "search_query: ").
type Embedding struct {
	Embedder    llm.Embedder
	Model       string
	ID          string
	QueryPrefix string
	DocPrefix   string
}

type Service struct {
	db      *sql.DB
	vectors *vectorIndex
	rec     *telemetry.Recorder
	current func() Embedding
}

func NewService(db *sql.DB, rec *telemetry.Recorder, current func() Embedding) *Service {
	return &Service{db: db, vectors: newVectorIndex(), rec: rec, current: current}
}

const (
	rrfK          = 60
	minSimilarity = 0.45
	queryTimeout  = 2 * time.Second
)

// Search never fails because of the semantic side: if embeddings are off
// or unavailable, it quietly returns word matches.
func (s *Service) Search(ctx context.Context, query string, limit int) ([]Hit, error) {
	start := time.Now()
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	lexical, err := s.lexical(ctx, query, limit*2)
	if err != nil {
		return nil, err
	}
	semantic := s.semantic(ctx, query, limit*2)

	fused := map[string]*Hit{}
	for rank, h := range lexical {
		h := h
		h.Score = 1.0 / float64(rrfK+rank+1)
		h.ByWords = true
		fused[h.NoteID] = &h
	}
	var missing []string
	for rank, v := range semantic {
		score := 1.0 / float64(rrfK+rank+1)
		if h, ok := fused[v.noteID]; ok {
			h.Score += score
			h.ByMeaning = true
			continue
		}
		fused[v.noteID] = &Hit{NoteID: v.noteID, Score: score, ByMeaning: true, Snippet: excerpt(v.snippet)}
		missing = append(missing, v.noteID)
	}
	if err := s.fillMeta(ctx, fused, missing); err != nil {
		return nil, err
	}

	out := make([]Hit, 0, len(fused))
	for _, h := range fused {
		if h.Title != "" || h.ByWords || h.UpdatedAt != 0 {
			out = append(out, *h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	if len(out) > limit {
		out = out[:limit]
	}
	s.rec.Since(telemetry.SearchMs, start, nil)
	s.rec.Record(telemetry.SearchSemantic, boolf(len(semantic) > 0), nil)
	return out, nil
}

func (s *Service) lexical(ctx context.Context, query string, limit int) ([]Hit, error) {
	terms := ftsTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	run := func(match string) ([]Hit, error) {
		rows, err := s.db.QueryContext(ctx,
			`SELECT n.id, n.title, COALESCE(f.name, ''), snippet(notes_fts, 1, char(2), char(3), '…', 14), n.updated_at
			 FROM notes_fts JOIN notes n ON n.rowid = notes_fts.rowid
			 LEFT JOIN folders f ON f.id = n.folder_id
			 WHERE notes_fts MATCH ? AND n.deleted_at IS NULL
			 ORDER BY bm25(notes_fts, 4.0, 1.0) LIMIT ?`, match, limit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []Hit
		for rows.Next() {
			var h Hit
			if err := rows.Scan(&h.NoteID, &h.Title, &h.Folder, &h.Snippet, &h.UpdatedAt); err != nil {
				return nil, err
			}
			out = append(out, h)
		}
		return out, rows.Err()
	}
	// All terms first (precise); fall back to any term (forgiving).
	hits, err := run(strings.Join(terms, " "))
	if err != nil || len(hits) > 0 || len(terms) == 1 {
		return hits, err
	}
	return run(strings.Join(terms, " OR "))
}

// ftsTerms turns free text into safe FTS5 prefix terms.
func ftsTerms(q string) []string {
	var terms []string
	for _, f := range strings.FieldsFunc(q, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
		terms = append(terms, `"`+f+`"*`)
	}
	return terms
}

func (s *Service) semantic(ctx context.Context, query string, limit int) []vectorHit {
	emb := s.current()
	if emb.Embedder == nil || s.vectors.size() == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	vecs, err := emb.Embedder.Embed(ctx, emb.Model, []string{emb.QueryPrefix + query})
	if err != nil || len(vecs) == 0 {
		return nil
	}
	return s.vectors.query(vecs[0], limit, minSimilarity)
}

func (s *Service) fillMeta(ctx context.Context, hits map[string]*Hit, ids []string) error {
	for _, id := range ids {
		h := hits[id]
		err := s.db.QueryRowContext(ctx,
			`SELECT n.title, COALESCE(f.name, ''), n.updated_at FROM notes n LEFT JOIN folders f ON f.id = n.folder_id
			 WHERE n.id = ? AND n.deleted_at IS NULL`, id).Scan(&h.Title, &h.Folder, &h.UpdatedAt)
		if err == sql.ErrNoRows {
			delete(hits, id) // vector for a deleted note; the indexer will catch up
			continue
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// excerpt drops the title prefix the chunker adds and trims for display.
func excerpt(chunkText string) string {
	if _, body, ok := strings.Cut(chunkText, "\n"); ok {
		chunkText = body
	}
	chunkText = strings.Join(strings.Fields(chunkText), " ")
	if r := []rune(chunkText); len(r) > 160 {
		return string(r[:160]) + "…"
	}
	return chunkText
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
