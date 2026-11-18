package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thynote/internal/notes"
)

// manageFolder renames or deletes a folder. Deleting never deletes notes:
// they move up to the parent folder (or become unfiled), as in the tree.
// Both undo: a delete puts every note back where it was.
func manageFolder(d Deps) Tool {
	type in struct {
		Folder   string `json:"folder"`
		RenameTo string `json:"rename_to"`
		Delete   bool   `json:"delete"`
	}
	return Tool{
		Name: "manage_folder", Effect: Write,
		Description: "Rename a folder (rename_to: a new name, or a full path to move it) or delete it (delete=true). " +
			"Deleting keeps its notes: they move up to the parent folder. Use list_folders to get the folder's name.",
		Params: `{"type":"object","properties":{"folder":{"type":"string"},` +
			`"rename_to":{"type":"string","description":"new name, e.g. \"Mathematics\""},` +
			`"delete":{"type":"boolean"}},"required":["folder"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if a.Delete {
				return fmt.Sprintf("Delete folder “%s” (its notes move up a level)", a.Folder)
			}
			return fmt.Sprintf("Rename folder “%s” to “%s”", a.Folder, a.RenameTo)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			path, isNew, choices := resolveFolder(ctx, d, a.Folder)
			switch {
			case len(choices) > 1:
				return Result{Output: ambiguousFolder(a.Folder, choices, "changed")}, nil
			case isNew || path == "":
				return Result{Output: fmt.Sprintf("There's no folder called “%s”. Call list_folders to see them.", a.Folder)}, nil
			}
			if a.Delete {
				return deleteFolder(ctx, d, path)
			}
			to := notes.CleanPath(a.RenameTo)
			if to == "" {
				return Result{Output: "Nothing to do: pass rename_to or delete=true."}, nil
			}
			if !strings.Contains(to, "/") {
				// A bare new name renames in place: School/Math → School/Mathematics.
				if i := strings.LastIndex(path, "/"); i >= 0 {
					to = path[:i] + "/" + to
				}
			}
			if strings.EqualFold(to, path) {
				return Result{Output: fmt.Sprintf("“%s” already has that name.", path)}, nil
			}
			if err := renameFolder(ctx, d, path, to); err != nil {
				return Result{}, err
			}
			return Result{
				Output: fmt.Sprintf("Renamed “%s” to “%s”.", path, to),
				Undo:   func(ctx context.Context) error { return renameFolder(ctx, d, to, path) },
			}, nil
		},
	}
}

// renameFolder renames a folder and the schedule's links to it, as the
// tree does.
func renameFolder(ctx context.Context, d Deps, from, to string) error {
	if err := d.Notes.RenameFolder(ctx, from, to); err != nil {
		return err
	}
	if d.Schedule != nil {
		return d.Schedule.RenameFolder(ctx, from, to)
	}
	return nil
}

func deleteFolder(ctx context.Context, d Deps, path string) (Result, error) {
	// Remember where everything was, for undo: every folder in the subtree,
	// and each note's folder.
	folders, err := d.Notes.Folders(ctx)
	if err != nil {
		return Result{}, err
	}
	var subfolders []string
	for _, f := range folders {
		if inAny(f.Name, []string{path}) {
			subfolders = append(subfolders, f.Name)
		}
	}
	all, err := d.Notes.Scan(ctx, 0, 100000)
	if err != nil {
		return Result{}, err
	}
	where := map[string]string{} // note id → folder
	for _, n := range all {
		if inAny(n.Folder, []string{path}) {
			where[n.ID] = n.Folder
		}
	}
	if err := d.Notes.DeleteFolder(ctx, path); err != nil {
		return Result{}, err
	}
	parent := "the top level"
	if i := strings.LastIndex(path, "/"); i >= 0 {
		parent = path[:i]
	}
	return Result{
		Output: fmt.Sprintf("Deleted folder “%s”. Its %d note(s) moved to %s; none were deleted.", path, len(where), parent),
		Undo: func(ctx context.Context) error {
			for _, f := range subfolders {
				if err := d.Notes.CreateFolder(ctx, f); err != nil {
					return err
				}
			}
			for id, folder := range where {
				if err := d.Notes.Move(ctx, id, folder); err != nil {
					return err
				}
			}
			return nil
		},
	}, nil
}

// restoreNote brings a note back from the trash; with no title it lists
// what the trash holds.
func restoreNote(d Deps) Tool {
	type in struct {
		Title string `json:"title"`
	}
	return Tool{
		Name: "restore_note", Effect: Write, Egress: true,
		Covers:      []string{"trash", "deleted", "delete", "restore", "recycle", "bin", "undelete"},
		Description: "Bring a deleted note back from the trash, by its title. With no title, lists what's in the trash. It can't empty the trash or delete notes for good.",
		Params:      `{"type":"object","properties":{"title":{"type":"string","description":"the deleted note's title (or id)"}}}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if a.Title == "" {
				return "Look in the trash"
			}
			return fmt.Sprintf("Restore “%s” from the trash", a.Title)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			trash, err := d.Notes.Trash(ctx, 200)
			if err != nil {
				return Result{}, err
			}
			limits := fmt.Sprintf("(You can restore notes from the trash, but not delete them for good. The user can do that on the Trash page, at the bottom of the sidebar; otherwise notes leave the trash by themselves %d days after they were deleted.)\n", notes.TrashDays)
			if len(trash) == 0 {
				return Result{Output: "The trash is empty.\n" + limits}, nil
			}
			want := strings.ToLower(strings.TrimSpace(strings.Trim(a.Title, `"'“”`)))
			var matches []notes.Trashed
			for _, t := range trash {
				if want != "" && (t.ID == a.Title || strings.ToLower(t.Title) == want) {
					matches = []notes.Trashed{t}
					break
				}
				if want != "" && strings.Contains(strings.ToLower(t.Title), want) {
					matches = append(matches, t)
				}
			}
			if len(matches) != 1 {
				var b strings.Builder
				switch {
				case want == "":
					b.WriteString("In the trash, most recently deleted first:\n")
				case len(matches) == 0:
					fmt.Fprintf(&b, "Nothing in the trash is called “%s”. It holds:\n", a.Title)
				default:
					fmt.Fprintf(&b, "%d deleted notes match “%s”; pass the exact title:\n", len(matches), a.Title)
					trash = matches
				}
				for i, t := range trash {
					if i == 15 {
						fmt.Fprintf(&b, "…and %d more.\n", len(trash)-15)
						break
					}
					fmt.Fprintf(&b, "- %q, deleted %s\n", orUntitled(t.Title), relDay(time.UnixMilli(t.DeletedAt), clock()))
				}
				b.WriteString(limits)
				return Result{Output: b.String()}, nil
			}
			t := matches[0]
			if err := d.Notes.Restore(ctx, t.ID); err != nil {
				return Result{}, err
			}
			where := "unfiled"
			if t.Folder != "" {
				where = "in " + t.Folder
			}
			return Result{
				Output: fmt.Sprintf("Restored “%s” (%s).", orUntitled(t.Title), where),
				Refs:   []Ref{{NoteID: t.ID, Title: t.Title, Role: "changed"}},
				Undo:   func(ctx context.Context) error { return d.Notes.Delete(ctx, t.ID) },
			}, nil
		},
	}
}
