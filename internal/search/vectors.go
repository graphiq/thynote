package search

import (
	"context"
	"database/sql"
	"encoding/binary"
	"math"
	"sort"
	"sync"
)

// vectorIndex keeps every chunk vector of the active embedder in memory.
// Brute-force dot products over normalized vectors take a few milliseconds
// for tens of thousands of chunks, far below what a personal notes app
// reaches, so an ANN structure would be complexity without payoff.
type vectorIndex struct {
	mu       sync.RWMutex
	embedder string
	byNote   map[string][]chunkVec
}

type chunkVec struct {
	text string
	vec  []float32
}

func newVectorIndex() *vectorIndex {
	return &vectorIndex{byNote: map[string][]chunkVec{}}
}

// load replaces the index with vectors produced by embedder.
func (v *vectorIndex) load(ctx context.Context, db *sql.DB, embedder string) error {
	rows, err := db.QueryContext(ctx, `SELECT note_id, text, vector FROM chunks WHERE embedder = ? ORDER BY note_id, ord`, embedder)
	if err != nil {
		return err
	}
	defer rows.Close()
	next := map[string][]chunkVec{}
	for rows.Next() {
		var id, text string
		var blob []byte
		if err := rows.Scan(&id, &text, &blob); err != nil {
			return err
		}
		next[id] = append(next[id], chunkVec{text: text, vec: decode(blob)})
	}
	v.mu.Lock()
	v.embedder, v.byNote = embedder, next
	v.mu.Unlock()
	return rows.Err()
}

func (v *vectorIndex) set(noteID string, chunks []chunkVec) {
	v.mu.Lock()
	if len(chunks) == 0 {
		delete(v.byNote, noteID)
	} else {
		v.byNote[noteID] = chunks
	}
	v.mu.Unlock()
}

func (v *vectorIndex) size() int {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return len(v.byNote)
}

type vectorHit struct {
	noteID   string
	score    float32
	snippet  string   // the best chunk's text
	snippets []string // the best few chunks (best first) above the bar, for placing the match in a long note
}

// chunksPerHit is how many matching chunks a hit carries: a long note can
// answer in more than one place.
const chunksPerHit = 3

// query returns the best-matching notes, scored by their best chunk.
func (v *vectorIndex) query(q []float32, limit int, minScore float32) []vectorHit {
	normalize(q)
	v.mu.RLock()
	hits := make([]vectorHit, 0, len(v.byNote))
	type scored struct {
		text  string
		score float32
	}
	for id, chunks := range v.byNote {
		var top []scored // the best chunksPerHit, best first
		for _, c := range chunks {
			s := dot(q, c.vec)
			if s < minScore {
				continue
			}
			i := sort.Search(len(top), func(i int) bool { return top[i].score < s })
			if i < chunksPerHit {
				top = append(top[:i], append([]scored{{c.text, s}}, top[i:]...)...)
				if len(top) > chunksPerHit {
					top = top[:chunksPerHit]
				}
			}
		}
		if len(top) == 0 {
			continue
		}
		h := vectorHit{noteID: id, score: top[0].score, snippet: top[0].text}
		for _, t := range top {
			h.snippets = append(h.snippets, t.text)
		}
		hits = append(hits, h)
	}
	v.mu.RUnlock()
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func dot(a, b []float32) float32 {
	if len(a) != len(b) {
		return -1
	}
	var s float32
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func normalize(v []float32) {
	var n float64
	for _, x := range v {
		n += float64(x) * float64(x)
	}
	if n == 0 {
		return
	}
	inv := float32(1 / math.Sqrt(n))
	for i := range v {
		v[i] *= inv
	}
}

func encode(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
	}
	return b
}

func decode(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}
