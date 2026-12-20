package search

import (
	"context"
	"sync"
	"time"

	"thynote/internal/telemetry"
)

// NoteSource is what the indexer needs from the notes package.
type NoteSource interface {
	Plain(ctx context.Context, id string) (title, plain string, err error)
	AllIDs(ctx context.Context) ([]string, error)
}

// IndexStatus is shown in settings so the user knows whether semantic
// search is actually working.
type IndexStatus struct {
	Embedder  string `json:"embedder"` // "" when off
	Notes     int    `json:"notes"`    // notes with vectors
	Pending   int    `json:"pending"`
	LastError string `json:"lastError"`
}

const (
	debounce   = 1500 * time.Millisecond // let typing settle before embedding
	batchSize  = 16
	jobTimeout = 60 * time.Second
	retryAfter = 30 * time.Second
)

// Indexer embeds notes in the background. Saving a note never waits on it,
// and an unavailable embedder only pauses semantic indexing.
type Indexer struct {
	svc   *Service
	notes NoteSource

	mu      sync.Mutex
	pending map[string]struct{}
	timer   *time.Timer
	lastErr string
	work    chan struct{}

	// OnIndexed, if set, hears about each note whose vectors were just
	// updated (the UI re-checks its folder suggestion then).
	OnIndexed func(noteID string)
}

func NewIndexer(svc *Service, notes NoteSource) *Indexer {
	return &Indexer{svc: svc, notes: notes, pending: map[string]struct{}{}, work: make(chan struct{}, 1)}
}

// Start loads vectors for the current embedder and begins processing.
func (ix *Indexer) Start(ctx context.Context) {
	ix.Reload(ctx)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ix.work:
				ix.drain(ctx)
			}
		}
	}()
}

// Reload switches to the current embedder and queues notes whose vectors
// are missing or stale. Call after settings change.
func (ix *Indexer) Reload(ctx context.Context) {
	emb := ix.svc.current()
	if emb.Embedder == nil {
		ix.svc.vectors.load(ctx, ix.svc.db, "") // empties the index
		return
	}
	if err := ix.svc.vectors.load(ctx, ix.svc.db, emb.ID); err != nil {
		ix.setErr(err)
	}
	ids, err := ix.notes.AllIDs(ctx)
	if err != nil {
		return
	}
	ix.svc.vectors.mu.RLock()
	var stale []string
	for _, id := range ids {
		if _, ok := ix.svc.vectors.byNote[id]; !ok {
			stale = append(stale, id)
		}
	}
	ix.svc.vectors.mu.RUnlock()
	ix.Enqueue(stale...)
}

// Enqueue schedules notes for (re)indexing after a short quiet period.
func (ix *Indexer) Enqueue(ids ...string) {
	if len(ids) == 0 {
		return
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	for _, id := range ids {
		ix.pending[id] = struct{}{}
	}
	if ix.timer == nil {
		ix.timer = time.AfterFunc(debounce, ix.signal)
	} else {
		ix.timer.Reset(debounce)
	}
}

func (ix *Indexer) signal() {
	select {
	case ix.work <- struct{}{}:
	default:
	}
}

func (ix *Indexer) Status() IndexStatus {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	return IndexStatus{
		Embedder:  ix.svc.current().ID,
		Notes:     ix.svc.vectors.size(),
		Pending:   len(ix.pending),
		LastError: ix.lastErr,
	}
}

func (ix *Indexer) drain(ctx context.Context) {
	ix.mu.Lock()
	ids := make([]string, 0, len(ix.pending))
	for id := range ix.pending {
		ids = append(ids, id)
	}
	ix.mu.Unlock()

	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		// Off the list before it's read: a change made meanwhile puts it back
		// on, instead of being taken for done.
		ix.mu.Lock()
		delete(ix.pending, id)
		ix.mu.Unlock()
		err := ix.index(ctx, id)
		ix.mu.Lock()
		if err != nil {
			ix.pending[id] = struct{}{}
			ix.lastErr = err.Error()
			ix.mu.Unlock()
			ix.svc.rec.Record(telemetry.IndexError, 1, nil)
			time.AfterFunc(retryAfter, ix.signal) // keep the rest pending and try again later
			return
		}
		ix.lastErr = ""
		ix.mu.Unlock()
	}
}

func (ix *Indexer) index(ctx context.Context, noteID string) error {
	emb := ix.svc.current()
	if emb.Embedder == nil {
		return nil
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()

	title, plain, err := ix.notes.Plain(ctx, noteID)
	if err != nil { // deleted: drop its vectors
		ix.svc.vectors.set(noteID, nil)
		_, err := ix.svc.db.ExecContext(ctx, `DELETE FROM chunks WHERE note_id = ?`, noteID)
		return err
	}
	chunks := chunkNote(title, plain)

	// Reuse vectors for chunks whose text didn't change.
	known := map[string][]byte{}
	rows, err := ix.svc.db.QueryContext(ctx, `SELECT hash, vector FROM chunks WHERE note_id = ? AND embedder = ?`, noteID, emb.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var h string
		var v []byte
		if rows.Scan(&h, &v) == nil {
			known[h] = v
		}
	}
	rows.Close()

	vecs := make([][]float32, len(chunks))
	var todo []int
	for i, c := range chunks {
		if v, ok := known[c.hash]; ok {
			vecs[i] = decode(v)
		} else {
			todo = append(todo, i)
		}
	}
	for b := 0; b < len(todo); b += batchSize {
		batch := todo[b:min(b+batchSize, len(todo))]
		texts := make([]string, len(batch))
		for j, i := range batch {
			texts[j] = emb.DocPrefix + chunks[i].text
		}
		out, err := emb.Embedder.Embed(ctx, emb.Model, texts)
		if err != nil {
			return err
		}
		for j, i := range batch {
			if j < len(out) {
				normalize(out[j])
				vecs[i] = out[j]
			}
		}
	}

	if err := ix.replace(ctx, noteID, emb.ID, chunks, vecs); err != nil {
		return err
	}
	mem := make([]chunkVec, 0, len(chunks))
	for i, c := range chunks {
		if vecs[i] != nil {
			mem = append(mem, chunkVec{text: c.text, vec: vecs[i]})
		}
	}
	ix.svc.vectors.set(noteID, mem)
	if len(todo) > 0 {
		ix.svc.rec.Since(telemetry.IndexMs, start, nil)
	}
	if ix.OnIndexed != nil {
		ix.OnIndexed(noteID)
	}
	return nil
}

func (ix *Indexer) replace(ctx context.Context, noteID, embedder string, chunks []chunk, vecs [][]float32) error {
	tx, err := ix.svc.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM chunks WHERE note_id = ?`, noteID); err != nil {
		return err
	}
	for i, c := range chunks {
		if vecs[i] == nil {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO chunks (note_id, ord, text, hash, embedder, vector) VALUES (?, ?, ?, ?, ?, ?)`,
			noteID, i, c.text, c.hash, embedder, encode(vecs[i])); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (ix *Indexer) setErr(err error) {
	ix.mu.Lock()
	ix.lastErr = err.Error()
	ix.mu.Unlock()
}
