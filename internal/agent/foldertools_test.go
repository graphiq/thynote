package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestManageFolderRenameInPlaceAndUndo(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Limits", "epsilon-delta", "School/Math")
	res, err := manageFolder(d).Run(ctx, json.RawMessage(`{"folder":"Math","rename_to":"Mathematics"}`))
	if err != nil || !strings.Contains(res.Output, "School/Mathematics") {
		t.Fatalf("%v %s", err, res.Output)
	}
	if got := mustGet(t, ns, n.ID); got.Folder != "School/Mathematics" {
		t.Fatalf("note in %q", got.Folder)
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, ns, n.ID); got.Folder != "School/Math" {
		t.Fatalf("after undo: %q", got.Folder)
	}
}

func TestManageFolderDeleteKeepsNotesAndUndoes(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	a, _ := ns.CreateFromText(ctx, "Lab 1", "x", "School/Physics")
	b, _ := ns.CreateFromText(ctx, "Waves", "y", "School/Physics/Waves")
	res, err := manageFolder(d).Run(ctx, json.RawMessage(`{"folder":"School/Physics","delete":true}`))
	if err != nil || !strings.Contains(res.Output, "none were deleted") {
		t.Fatalf("%v %s", err, res.Output)
	}
	for _, id := range []string{a.ID, b.ID} {
		if got := mustGet(t, ns, id); got.Folder != "School" {
			t.Fatalf("note %s in %q, want School", got.Title, got.Folder)
		}
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if mustGet(t, ns, a.ID).Folder != "School/Physics" || mustGet(t, ns, b.ID).Folder != "School/Physics/Waves" {
		t.Fatal("undo didn't put the notes back")
	}
	// A folder that doesn't exist is reported, not created.
	if res, _ := manageFolder(d).Run(ctx, json.RawMessage(`{"folder":"Nope","delete":true}`)); !strings.Contains(res.Output, "no folder called") {
		t.Fatal(res.Output)
	}
}

func TestRestoreNoteFromTrash(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Shopping", "milk", "Personal")
	ns.Delete(ctx, n.ID)
	res, _ := restoreNote(d).Run(ctx, json.RawMessage(`{}`))
	if !strings.Contains(res.Output, `"Shopping", deleted today`) {
		t.Fatalf("listing: %s", res.Output)
	}
	// The listing says what the tool can't do, so a model asked to empty
	// the trash doesn't offer to.
	if !strings.Contains(res.Output, "not delete them for good") || !strings.Contains(res.Output, "30 days") {
		t.Fatalf("listing doesn't state its limits: %s", res.Output)
	}
	res, err := restoreNote(d).Run(ctx, json.RawMessage(`{"title":"shopping"}`))
	if err != nil || !strings.Contains(res.Output, "Restored “Shopping” (in Personal)") {
		t.Fatalf("%v %s", err, res.Output)
	}
	if _, err := ns.Get(ctx, n.ID); err != nil {
		t.Fatal("not restored")
	}
	res.Undo(ctx)
	if res, _ := restoreNote(d).Run(ctx, json.RawMessage(`{"title":"groceries"}`)); !strings.Contains(res.Output, "Nothing in the trash is called") {
		t.Fatal(res.Output)
	}
}
