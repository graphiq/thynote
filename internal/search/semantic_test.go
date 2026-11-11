package search

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"thynote/internal/llm"
	"thynote/internal/store"
)

// slowEmbedder takes `delay` per call, like a model loading from cold.
type slowEmbedder struct {
	delay     time.Duration
	cancelled atomic.Bool
	finished  atomic.Int32
}

func (e *slowEmbedder) Embed(ctx context.Context, _ string, texts []string) ([][]float32, error) {
	select {
	case <-time.After(e.delay):
	case <-ctx.Done():
		e.cancelled.Store(true)
		return nil, ctx.Err()
	}
	e.finished.Add(1)
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1, 0}
	}
	return out, nil
}

// A cold model must not lose its load: the search answers with words in
// time, and the embedding request runs to completion in the background.
func TestColdModelKeepsLoadingAfterSearchGivesUp(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	emb := &slowEmbedder{delay: queryTimeout + 500*time.Millisecond}
	s := NewService(db, nil, func() Embedding { return Embedding{Embedder: emb, Model: "m", ID: "x/m"} })
	s.vectors.set("n1", []chunkVec{{vec: []float32{1, 0}, text: "hello"}})

	start := time.Now()
	if hits := s.semantic(context.Background(), "q", 5); hits != nil {
		t.Fatalf("cold model should fall back, got %v", hits)
	}
	if waited := time.Since(start); waited > queryTimeout+300*time.Millisecond {
		t.Fatalf("search waited %v", waited)
	}
	time.Sleep(time.Second)
	if emb.cancelled.Load() || emb.finished.Load() != 1 {
		t.Fatalf("load was cancelled=%v finished=%d", emb.cancelled.Load(), emb.finished.Load())
	}

	emb.delay = 0 // now warm
	if hits := s.semantic(context.Background(), "q", 5); len(hits) != 1 {
		t.Fatalf("warm model should match, got %v", hits)
	}
}

var _ llm.Embedder = (*slowEmbedder)(nil)
