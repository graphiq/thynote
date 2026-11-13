package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// renameNote changes a note's title. (Without it, models tried to "rename"
// by creating a copy and deleting the original.)
func renameNote(d Deps) Tool {
	type in struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	return Tool{
		Name: "rename_note", Effect: Write,
		Description: "Change a note's title. The content stays as it is.",
		Params:      `{"type":"object","properties":{"id":{"type":"string"},"title":{"type":"string","description":"the new title"}},"required":["id","title"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return fmt.Sprintf("Rename %s to “%s”", noteLabel(ctx, d, a.ID), strings.TrimSpace(a.Title))
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			title := strings.TrimSpace(a.Title)
			if title == "" {
				return Result{}, fmt.Errorf("the new title is empty")
			}
			before, err := findNote(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			a.ID = before.ID
			if _, err := d.Notes.Save(ctx, before.ID, title, before.Body); err != nil {
				return Result{}, err
			}
			return Result{
				Output: fmt.Sprintf("Renamed “%s” to “%s”.", orUntitled(before.Title), title),
				Refs:   []Ref{{NoteID: before.ID, Title: title, Role: "changed"}},
				Undo: func(ctx context.Context) error {
					cur, err := d.Notes.Get(ctx, before.ID)
					if err != nil {
						return err
					}
					_, err = d.Notes.Save(ctx, before.ID, before.Title, cur.Body) // only the title goes back
					return err
				},
			}, nil
		},
	}
}

// replaceInNote edits text in place, keeping the note's formatting.
func replaceInNote(d Deps) Tool {
	type in struct {
		ID      string `json:"id"`
		Find    string `json:"find"`
		Replace string `json:"replace"`
		All     bool   `json:"all"`
	}
	return Tool{
		Name: "replace_in_note", Effect: Write,
		Description: "Change text inside a note: replaces the exact text `find` with `replace` (first match, or every match with all=true). " +
			"Use it to correct, update or remove text (an empty `replace` deletes it). `replace` may use Markdown. Read the note first so `find` matches its wording.",
		Params: `{"type":"object","properties":{"id":{"type":"string"},"find":{"type":"string"},"replace":{"type":"string"},` +
			`"all":{"type":"boolean","description":"replace every match, not just the first"}},"required":["id","find","replace"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if a.Replace == "" {
				return fmt.Sprintf("Remove “%s” from %s", clipText(a.Find, 60), noteLabel(ctx, d, a.ID))
			}
			return fmt.Sprintf("In %s, change “%s” to “%s”", noteLabel(ctx, d, a.ID), clipText(a.Find, 60), clipText(a.Replace, 60))
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			before, err := findNote(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			a.ID = before.ID
			n, err := d.Notes.ReplaceText(ctx, a.ID, a.Find, a.Replace, a.All)
			if err != nil {
				return Result{}, err
			}
			if n == 0 {
				// Not an error the run should stop on: the model can read the note and retry.
				return Result{Output: fmt.Sprintf("“%s” isn't in the note (it may be split by formatting). Nothing changed. Read the note and use its exact wording.", a.Find)}, nil
			}
			return Result{
				Output: fmt.Sprintf("Replaced %d occurrence(s).", n),
				Refs:   []Ref{{NoteID: a.ID, Title: before.Title, Role: "changed"}},
				Undo: func(ctx context.Context) error {
					_, err := d.Notes.Save(ctx, before.ID, before.Title, before.Body)
					return err
				},
			}, nil
		},
	}
}
