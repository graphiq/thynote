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
