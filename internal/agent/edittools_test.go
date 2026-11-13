package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"thynote/internal/notes"
)

func TestReplaceInNoteKeepsFormattingAndUndoes(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Groceries", "- eggs\n- rice", "")
	// Make "eggs" bold, so we can check formatting survives the edit.
	bold := strings.Replace(mustGet(t, ns, n.ID).Body, `{"type":"text","text":"eggs"}`, `{"type":"text","marks":[{"type":"bold"}],"text":"eggs"}`, 1)
	ns.Save(ctx, n.ID, "Groceries", bold)

	res, err := replaceInNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","find":"Rice","replace":"pasta"}`))
	if err != nil {
		t.Fatal(err)
	}
	got := mustGet(t, ns, n.ID)
	if !strings.Contains(got.Plain, "pasta") || strings.Contains(got.Plain, "rice") {
		t.Fatalf("not replaced: %q (%s)", got.Plain, res.Output)
	}
	if !strings.Contains(got.Body, `"bold"`) {
		t.Fatal("formatting was lost")
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, ns, n.ID); !strings.Contains(got.Plain, "rice") {
		t.Fatalf("undo didn't restore: %q", got.Plain)
	}
}

func TestReplaceInNoteMissingTextChangesNothing(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Groceries", "- eggs", "")
	res, err := replaceInNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","find":"bread","replace":"x"}`))
	if err != nil || res.Undo != nil || !strings.Contains(res.Output, "Nothing changed") {
		t.Fatalf("%q %v", res.Output, err)
	}
}

func TestRenameNoteKeepsContent(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Untitled thoughts", "some ideas", "")
	res, err := renameNote(d).Run(ctx, json.RawMessage(`{"id":"`+n.ID+`","title":"Ideas"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, ns, n.ID); got.Title != "Ideas" || !strings.Contains(got.Plain, "some ideas") {
		t.Fatalf("%+v", got)
	}
	res.Undo(ctx)
	if got := mustGet(t, ns, n.ID); got.Title != "Untitled thoughts" {
		t.Fatalf("undo: %q", got.Title)
	}
}

func mustGet(t *testing.T, ns *notes.Service, id string) notes.Note {
	t.Helper()
	n, err := ns.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Models often pass a note's title where its id goes; that should just work.
func TestToolsAcceptATitleForTheID(t *testing.T) {
	d, ns := folderDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Untitled thoughts", "some ideas", "")
	if _, err := renameNote(d).Run(ctx, json.RawMessage(`{"id":"untitled thoughts","title":"Ideas"}`)); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, ns, n.ID); got.Title != "Ideas" {
		t.Fatalf("title %q", got.Title)
	}
	// An unknown title explains how to recover.
	_, err := renameNote(d).Run(ctx, json.RawMessage(`{"id":"Nope","title":"x"}`))
	if err == nil || !strings.Contains(err.Error(), "search_notes") {
		t.Fatalf("%v", err)
	}
}

func TestPassageIncludesTheAnswer(t *testing.T) {
	text := strings.Repeat("Filler about other days and other things. ", 30) +
		"Mum reminded me about the dentist. The dentist appointment is on Friday at 4:30 pm at the clinic. " +
		strings.Repeat("More unrelated text follows here. ", 30)
	p := passage(text, "dentist appointment", 420)
	if !strings.Contains(p, "4:30") || len([]rune(p)) > 460 {
		t.Fatalf("%d chars: %q", len([]rune(p)), p)
	}
	if passage(text, "zebra", 420) != "" {
		t.Fatal("no match should give no passage")
	}
}

func TestPassageWithoutSpacesDoesNotPanic(t *testing.T) {
	text := strings.Repeat("漢字", 400) + "牙医" + strings.Repeat("漢字", 400)
	if p := passage(text, "牙医 appointment", 100); !strings.Contains(p, "牙医") {
		t.Fatalf("%q", p)
	}
}
