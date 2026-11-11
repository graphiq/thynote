package notes_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"thynote/internal/notes"
	"thynote/internal/store"
)

func TestPurgeOnlyLongDeletedNotes(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := notes.NewService(db)
	live, _ := s.Create(ctx, "", "")
	recent, _ := s.Create(ctx, "", "")
	old, _ := s.Create(ctx, "", "")
	s.Delete(ctx, recent.ID)
	s.Delete(ctx, old.ID)
	db.Exec(`UPDATE notes SET deleted_at = ? WHERE id = ?`, time.Now().AddDate(0, 0, -40).UnixMilli(), old.ID)
	if _, err := db.Exec(`INSERT INTO tasks (id, note_id, fingerprint, text, source, created_at, updated_at) VALUES ('t1', ?, 'f', 'x', 'extracted', 0, 0)`, old.ID); err != nil {
		t.Fatal(err)
	}

	n, err := s.PurgeDeleted(ctx, time.Now().AddDate(0, 0, -30))
	if err != nil || n != 1 {
		t.Fatalf("purged %d, %v", n, err)
	}
	if err := s.Restore(ctx, recent.ID); err != nil {
		t.Fatalf("recently deleted note must stay restorable: %v", err)
	}
	if _, err := s.Get(ctx, live.ID); err != nil {
		t.Fatal(err)
	}
	var tasks int
	db.QueryRow(`SELECT COUNT(*) FROM tasks WHERE note_id = ?`, old.ID).Scan(&tasks)
	if tasks != 0 {
		t.Fatal("tasks of a purged note should go with it")
	}
}
