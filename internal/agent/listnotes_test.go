package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The case that went wrong: "which note has Arabic in it?" was answered with
// whatever search ranked first. list_notes can actually tell.
func TestListNotesFindsTheArabicNote(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Bugs to fix", "tree doesn't scroll to the open note", "Projects/thynote")
	ns.CreateFromText(ctx, "ملاحظات الفيزياء", "Physics\nهذه فقرة عربية عن قانون نيوتن", "")

	res, err := listNotes(d).Run(ctx, json.RawMessage(`{"written_in":"Arabic"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Refs) != 1 || res.Refs[0].Title != "ملاحظات الفيزياء" {
		t.Fatalf("wrong notes: %+v\n%s", res.Refs, res.Output)
	}
	// The excerpt is the Arabic line, not the note's first (English) line.
	if !strings.Contains(res.Output, "هذه فقرة") || !strings.Contains(res.Output, `written_in="Arabic, Latin"`) {
		t.Fatalf("output: %s", res.Output)
	}
}

func TestListNotesFiltersByFolderIncludingSubfolders(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Roadmap", "plans", "Projects/thynote")
	ns.CreateFromText(ctx, "Groceries", "milk", "Personal")

	res, err := listNotes(d).Run(ctx, json.RawMessage(`{"folder":"projects"}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Refs) != 1 || res.Refs[0].Title != "Roadmap" {
		t.Fatalf("got %+v", res.Refs)
	}
}

func TestRepliesNeverShowNoteIDs(t *testing.T) {
	in := `It's in the note "Bugs to fix" (id=01a1cc34-6bfe-7eeb-8dad-87560c2f0736) in Projects.`
	if got := stripIDs(in); got != `It's in the note "Bugs to fix" in Projects.` {
		t.Fatalf("%q", got)
	}
}
