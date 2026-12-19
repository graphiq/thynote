package notes_test

import (
	"context"
	"path/filepath"
	"testing"

	"thynote/internal/notes"
	"thynote/internal/store"
)

// Deleting a folder with its notes trashes all of them, and undo puts every
// folder, colour and note back where it was.
func TestDeleteFolderAndNotes(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := notes.NewService(db)
	a, _ := s.CreateFromText(ctx, "a", "x", "School")
	b, _ := s.CreateFromText(ctx, "b", "x", "School/Physics")
	old, _ := s.CreateFromText(ctx, "trashed before", "x", "School")
	other, _ := s.CreateFromText(ctx, "other", "x", "Schoolyard")
	s.Delete(ctx, old.ID)
	s.CreateFolder(ctx, "School/Empty")
	s.SetFolderColor(ctx, "School/Physics", "teal")

	gone, err := s.DeleteFolderAndNotes(ctx, "School")
	if err != nil || len(gone.Notes) != 2 || len(gone.Folders) != 3 {
		t.Fatalf("%+v %v", gone, err)
	}
	if trash, _ := s.Trash(ctx, 10); len(trash) != 3 {
		t.Fatalf("trash: %+v", trash)
	}
	if fs, _ := s.Folders(ctx); len(fs) != 1 || fs[0].Name != "Schoolyard" {
		t.Fatalf("folders left: %+v", fs)
	}
	if _, err := s.Get(ctx, other.ID); err != nil {
		t.Fatal("a folder with a similar name lost its note")
	}
	if _, err := s.DeleteFolderAndNotes(ctx, "Nowhere"); err == nil {
		t.Fatal("deleting a missing folder should say so")
	}

	if err := s.RestoreFolder(ctx, gone); err != nil {
		t.Fatal(err)
	}
	for id, folder := range map[string]string{a.ID: "School", b.ID: "School/Physics"} {
		if n, err := s.Get(ctx, id); err != nil || n.Folder != folder {
			t.Fatalf("%s: %+v %v", folder, n, err)
		}
	}
	if _, err := s.Get(ctx, old.ID); err == nil {
		t.Fatal("undo restored a note that was deleted earlier")
	}
	fs, _ := s.Folders(ctx)
	if len(fs) != 4 {
		t.Fatalf("folders: %+v", fs)
	}
	for _, f := range fs {
		if f.Name == "School/Physics" && f.Color != "teal" {
			t.Fatal("its colour is gone")
		}
	}
}
