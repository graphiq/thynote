package search

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"thynote/internal/store"
)

func TestSuggestFolderOnlyWhenClear(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := NewService(db, nil, func() Embedding { return Embedding{} })
	long := strings.Repeat("words ", 20)

	db.Exec(`INSERT INTO folders (id, name, created_at) VALUES ('fa','Physics',0), ('fb','Cooking',0), ('fc','Solo',0), ('fd','New topic',0)`)
	note := func(id, folder string, vec []float32, text string) {
		var f any
		if folder != "" {
			f = folder
		}
		if _, err := db.Exec(`INSERT INTO notes (id, title, body, plain, folder_id, created_at, updated_at) VALUES (?, '', '', '', ?, 0, 0)`, id, f); err != nil {
			t.Fatal(err)
		}
		s.vectors.set(id, []chunkVec{{vec: vec, text: text}})
	}
	note("p1", "fa", []float32{1, 0, 0}, long)
	note("p2", "fa", []float32{0.9, 0.1, 0}, long)
	note("c1", "fb", []float32{0, 1, 0}, long)
	note("c2", "fb", []float32{0.1, 0.9, 0}, long)
	note("s1", "fc", []float32{0, 0, 1}, long)     // one note: too few to trust
	note("n1", "fd", []float32{0.8, 0, 0.6}, long) // "New topic": also a single note

	note("clear", "", []float32{0.95, 0.05, 0}, long)
	note("between", "", []float32{0.7, 0.7, 0}, long)
	note("short", "", []float32{1, 0, 0}, "pendulum")
	note("solo-ish", "", []float32{0, 0, 1}, long)
	// Closest to Physics on average, but its single nearest note is in New topic:
	// a new topic with too few notes; don't push it into Physics.
	note("veto", "", []float32{0.81, 0, 0.59}, long)

	ctx := context.Background()
	if g, _ := s.SuggestFolder(ctx, "clear"); g == nil || g.Folder != "Physics" {
		t.Fatalf("clear match: %+v", g)
	}
	for _, id := range []string{"between", "short", "veto", "missing"} {
		if g, _ := s.SuggestFolder(ctx, id); g != nil {
			t.Fatalf("%s should get no suggestion, got %+v", id, g)
		}
	}
}
