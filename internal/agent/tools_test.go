package agent

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"thynote/internal/notes"
	"thynote/internal/store"
)

func folderDeps(t *testing.T) (Deps, *notes.Service) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ns := notes.NewService(db)
	return Deps{Notes: ns}, ns
}

// The case that went wrong: "Linear Algebra" must mean the existing
// School/Linear Algebra, not a new top-level folder.
func TestMoveNoteUsesTheExistingNestedFolder(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	ns.Create(ctx, "School/Linear Algebra", "")
	n, _ := ns.Create(ctx, "", "")

	res, err := moveNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","folder":"linear algebra"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := ns.Get(ctx, n.ID); got.Folder != "School/Linear Algebra" {
		t.Fatalf("filed in %q (%s)", got.Folder, res.Output)
	}
	if f, _ := ns.Folders(ctx); len(f) != 2 { // School, School/Linear Algebra
		t.Fatalf("a folder was created: %+v", f)
	}
}

func TestMoveNoteToANewFolderSaysSoAndUndoRemovesIt(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	n, _ := ns.Create(ctx, "", "")
	res, err := moveNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","folder":"Recipes"}`))
	if err != nil || res.Output != "No folder matched, so a new folder was created: Recipes." {
		t.Fatalf("%q %v", res.Output, err)
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if f, _ := ns.Folders(ctx); len(f) != 0 {
		t.Fatalf("undo left the new folder: %+v", f)
	}
}

func TestAmbiguousNameIsNotGuessed(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	ns.Create(ctx, "School/Labs", "")
	ns.Create(ctx, "Work/Labs", "")
	if _, _, choices := resolveFolder(ctx, d, "Labs"); len(choices) != 2 {
		t.Fatalf("ambiguous name wasn't flagged: %v", choices)
	}
	// And moving there changes nothing, rather than making a third "Labs".
	n, _ := ns.Create(ctx, "", "")
	res, err := moveNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","folder":"labs"}`))
	if err != nil || res.Undo != nil {
		t.Fatalf("%q %v", res.Output, err)
	}
	if got, _ := ns.Get(ctx, n.ID); got.Folder != "" {
		t.Fatalf("moved to %q", got.Folder)
	}
	if f, _ := ns.Folders(ctx); len(f) != 4 { // School, School/Labs, Work, Work/Labs
		t.Fatalf("folders: %+v", f)
	}
}
