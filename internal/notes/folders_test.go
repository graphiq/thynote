package notes_test

import (
	"context"
	"path/filepath"
	"testing"

	"thynote/internal/notes"
	"thynote/internal/store"
)

func TestFolderRenameMergeAndDelete(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := notes.NewService(db)
	a, _ := s.Create(ctx, "DS", "")
	b, _ := s.Create(ctx, "Algorithms", "")
	s.Create(ctx, "", "")

	if err := s.RenameFolder(ctx, "DS", "Data Structures"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.InFolder(ctx, "Data Structures"); len(got) != 1 || got[0].ID != a.ID {
		t.Fatalf("rename: %+v", got)
	}
	// Renaming onto an existing folder merges.
	if err := s.RenameFolder(ctx, "Algorithms", "data structures"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.InFolder(ctx, "Data Structures"); len(got) != 2 {
		t.Fatalf("merge: %+v", got)
	}
	if f, _ := s.Folders(ctx); len(f) != 1 {
		t.Fatalf("folders after merge: %+v", f)
	}
	// Deleting a folder keeps its notes, unfiled.
	if err := s.DeleteFolder(ctx, "Data Structures"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.InFolder(ctx, ""); len(got) != 3 {
		t.Fatalf("unfiled after delete: %d", len(got))
	}
	if n, err := s.Get(ctx, b.ID); err != nil || n.Folder != "" {
		t.Fatalf("note b: %+v %v", n, err)
	}
}

func TestNestedFolders(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	s := notes.NewService(db)
	a, _ := s.Create(ctx, " School / Data Structures ", "")
	b, _ := s.Create(ctx, "School/Data Structures/Labs", "")
	s.Create(ctx, "School", "")

	names := func() (out []string) {
		f, _ := s.Folders(ctx)
		for _, x := range f {
			out = append(out, x.Name)
		}
		return
	}
	if got := names(); len(got) != 3 || got[0] != "School" || got[2] != "School/Data Structures/Labs" {
		t.Fatalf("ancestors not created: %v", got)
	}
	// Moving a folder carries its subfolders.
	if err := s.RenameFolder(ctx, "School/Data Structures", "Archive/DS"); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Get(ctx, b.ID); n.Folder != "Archive/DS/Labs" {
		t.Fatalf("child folder: %q", n.Folder)
	}
	if err := s.RenameFolder(ctx, "Archive", "Archive/DS/x"); err == nil {
		t.Fatal("moved a folder inside itself")
	}
	// Deleting moves notes up to the parent, never deletes them.
	if err := s.DeleteFolder(ctx, "Archive/DS"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{a.ID, b.ID} {
		if n, err := s.Get(ctx, id); err != nil || n.Folder != "Archive" {
			t.Fatalf("after delete: %+v %v", n, err)
		}
	}
	if got := names(); len(got) != 2 {
		t.Fatalf("subfolders not removed: %v", got)
	}
}
