package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"thynote/internal/notes"
	"thynote/internal/search"
	"thynote/internal/store"
)

func TestSearchForTodayListsTodaysNotes(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ns := notes.NewService(db)
	d := Deps{Notes: ns, Search: search.NewService(db, nil, func() search.Embedding { return search.Embedding{} })}
	ctx := context.Background()
	ns.CreateFromText(ctx, "Standup", "Shipped the find bar.", "")
	res, err := searchNotes(d).Run(ctx, json.RawMessage(`{"query":"today"}`))
	if err != nil || !strings.Contains(res.Output, "edited today") || !strings.Contains(res.Output, "find bar") || len(res.Refs) != 1 {
		t.Fatalf("%q %v", res.Output, err)
	}
	// A topic search that misses stays a plain miss.
	if res, _ := searchNotes(d).Run(ctx, json.RawMessage(`{"query":"pendulum"}`)); res.Output != "No matching notes." {
		t.Fatalf("%q", res.Output)
	}
}
