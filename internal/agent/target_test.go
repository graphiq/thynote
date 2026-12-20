package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"thynote/internal/llm"
)

func TestOtherNote(t *testing.T) {
	others := []Ref{{NoteID: "1", Title: "Index notes"}, {NoteID: "2", Title: "Rollout plan, old draft"}, {NoteID: "3", Title: "Budget"},
		{NoteID: "4", Title: "Budget 2026"}, {NoteID: "5", Title: "Notes"}, {NoteID: "6", Title: "Guitar practice"}, {NoteID: "7", Title: "Groceries"}, {NoteID: "8", Title: ""}}
	const open = "Incident, 14 November"
	for _, c := range []struct{ tool, ask, want string }{ // want: the ids it could be, "?" for none known, "" for no objection
		{"delete_note", "Delete my note called Index notes", "1"},
		{"delete_note", "delete “index notes” please", "1"},
		{"delete_note", "delete @Index notes", "1"},
		{"delete_note", "delete Budget 2026", "4"},
		{"delete_note", "delete the rollout draft", "2"},
		{"delete_note", "I don't need the guitar note anymore, delete it", "6"},
		{"delete_note", "delete the tortilla note", "?"},
		{"rename_note", "Rename Index notes to Postgres indexes", "1"},
		{"rename_note", "Change the title of Index notes to Budget", "1"},
		{"move_note", "Move Index notes to the Archive folder", "1"},
		{"append_to_note", `Add "check the plan" to Index notes`, "1"},
		{"append_to_note", "add this to Index notes: use real data", "1"},
		{"append_to_note", "add strings to the guitar note", "6"},

		{"delete_note", "delete this note", ""},
		{"delete_note", "delete it", ""},
		{"delete_note", "delete the note", ""},
		{"delete_note", "delete the open note", ""},
		{"delete_note", "delete the incident note", ""},
		{"delete_note", "Delete Incident, 14 November", ""},
		{"delete_note", "Delete this note, I already copied it into Index notes", ""},
		{"delete_note", "delete it, I copied it into my Index notes", ""},
		{"delete_note", "supprime cette note", ""},
		{"rename_note", "rename it to Groceries", ""},
		{"rename_note", "call this Budget 2026", "4"}, // told once, and the model can insist
		{"rename_note", "rename the note to Groceries", ""},
		{"move_note", "move it to Budget", ""},
		{"append_to_note", "add eggs and milk", ""},
		{"append_to_note", "add a summary of the incident at the top", ""},
		{"append_to_note", "add a line from Index notes to it", ""},
		{"append_to_note", "add it to my notes", ""},
		{"rewrite_note", "make it shorter", ""},
		{"rewrite_note", "rewrite the whole note as a checklist", ""},
		{"replace_in_note", "change 40 connections to 50", ""},
	} {
		got := ""
		if m, ok := otherNote(c.ask, c.tool, open, others); ok {
			for _, n := range m.notes {
				got += n.NoteID
			}
			if got == "" {
				got = "?"
			}
		}
		if got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.tool, c.ask, got, c.want)
		}
	}
}

// A model that takes the open note's id is sent back once; if it insists,
// the user is asked, even for a change that normally runs by itself.
func TestWrongNoteIsCaught(t *testing.T) {
	ctx := context.Background()
	rename := func(id string) llm.Message {
		return llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "1", Name: "rename_note",
			Args: json.RawMessage(fmt.Sprintf(`{"id":%q,"title":"Indexes"}`, id))}}}
	}
	done := llm.Message{Role: llm.RoleAssistant, Content: "Renamed."}
	for _, c := range []struct {
		name    string
		insists bool
	}{{"corrects itself", false}, {"insists", true}} {
		t.Run(c.name, func(t *testing.T) {
			d, _ := folderDeps(t)
			open, err := d.Notes.CreateFromText(ctx, "Incident", "checkout", "")
			if err != nil {
				t.Fatal(err)
			}
			other, err := d.Notes.CreateFromText(ctx, "Index notes", "partial", "")
			if err != nil {
				t.Fatal(err)
			}
			second := other.ID
			if c.insists {
				second = open.ID
			}
			reason := ""
			deny := ApproverFunc(func(_ context.Context, r ApprovalRequest) (Decision, error) { reason = r.Reason; return Deny, nil })
			p := &scripted{locality: llm.Local, replies: []llm.Message{rename(open.ID), rename(second), done}}
			l := limits()
			l.MaxSteps = 6
			NewRunner(Toolset(d), nil, deny, nil).Run(ctx, Request{Provider: p, Prompt: "Rename Index notes to Indexes", Limits: l,
				Scene: Scene{Open: &Ref{NoteID: open.ID, Title: "Incident"}}})
			last := p.seen[1][len(p.seen[1])-1].Content
			if !strings.Contains(last, other.ID) {
				t.Errorf("the model wasn't told the right id: %q", last)
			}
			if (reason != "") != c.insists {
				t.Errorf("asked the user: %q, want asked=%v", reason, c.insists)
			}
			if c.insists && !(strings.Contains(reason, "Index notes") && strings.Contains(reason, "Incident")) {
				t.Errorf("the card doesn't name both notes: %q", reason)
			}
			if n, _ := d.Notes.Get(ctx, open.ID); n.Title != "Incident" {
				t.Errorf("the open note was renamed to %q", n.Title)
			}
			if n, _ := d.Notes.Get(ctx, other.ID); (n.Title == "Indexes") == c.insists {
				t.Errorf("the named note is now %q", n.Title)
			}
		})
	}
}

// Titles the user didn't write stay on the device.
func TestMismatchAdviceKeepsTitlesFromTheCloud(t *testing.T) {
	m := meantNote{words: "guitar note", notes: []Ref{{NoteID: "6", Title: "Guitar practice"}}}
	if a := m.advice("delete_note", false); strings.Contains(a, "practice") || !strings.Contains(a, "search_notes") {
		t.Errorf("cloud advice: %q", a)
	}
	if a := m.advice("delete_note", true); !strings.Contains(a, "Guitar practice") {
		t.Errorf("local advice: %q", a)
	}
}
