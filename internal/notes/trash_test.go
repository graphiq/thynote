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

// Delete forever only touches notes in the trash; empty trash takes them all.
func TestDeleteForeverAndEmptyTrash(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := notes.NewService(db)
	live, _ := s.CreateFromText(ctx, "Live", "keep me", "")
	a, _ := s.CreateFromText(ctx, "A", "first", "School")
	b, _ := s.CreateFromText(ctx, "B", "second", "")
	s.Delete(ctx, a.ID)
	s.Delete(ctx, b.ID)

	if err := s.DeleteForever(ctx, live.ID); err != notes.ErrNotFound {
		t.Fatalf("a live note was deleted for good: %v", err)
	}
	if _, err := s.GetTrashed(ctx, live.ID); err == nil {
		t.Fatal("GetTrashed returned a live note")
	}
	got, err := s.GetTrashed(ctx, a.ID)
	if err != nil || got.Title != "A" || got.Folder != "School" {
		t.Fatalf("GetTrashed: %+v %v", got, err)
	}
	if err := s.DeleteForever(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if trash, _ := s.Trash(ctx, 10); len(trash) != 1 || trash[0].ID != b.ID {
		t.Fatalf("trash after deleting A forever: %+v", trash)
	}
	if n, err := s.EmptyTrash(ctx); err != nil || n != 1 {
		t.Fatalf("empty trash: %d %v", n, err)
	}
	if trash, _ := s.Trash(ctx, 10); len(trash) != 0 {
		t.Fatalf("trash not empty: %+v", trash)
	}
	if _, err := s.Get(ctx, live.ID); err != nil {
		t.Fatal("empty trash touched a live note")
	}
}
