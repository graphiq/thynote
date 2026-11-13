package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/search"
	"thynote/internal/tasks"
	"thynote/internal/telemetry"
)

// Deps are the services tools act on.
type Deps struct {
	Notes    *notes.Service
	Search   *search.Service
	Tasks    *tasks.Service
	Schedule *schedule.Service
	Reports  *telemetry.Reporter
}

// Toolset is everything the assistant can do. Adding a capability means
// adding one Tool here, with an honest Effect and Egress.
func Toolset(d Deps) []Tool {
	return []Tool{
		searchNotes(d), readNote(d), listNotes(d), listFolders(d), listTasks(d), getSchedule(d), usageReport(d),
		createNote(d), appendToNote(d), replaceInNote(d), renameNote(d), moveNote(d), addTask(d), completeTask(d),
		deleteNote(d),
	}
}

func searchNotes(d Deps) Tool {
	type in struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	return Tool{
		Name: "search_notes", Effect: Read, Egress: true,
		Description: "Search the user's notes by words and meaning. Returns ids, titles and excerpts.",
		Params:      `{"type":"object","properties":{"query":{"type":"string"},"limit":{"type":"integer","description":"default 8"}},"required":["query"]}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return fmt.Sprintf("Search notes for “%s”", a.Query)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			if a.Limit <= 0 || a.Limit > 20 {
				a.Limit = 8
			}
			hits, err := d.Search.Search(ctx, a.Query, a.Limit)
			if err != nil {
				return Result{}, err
			}
			if len(hits) == 0 {
				// Small models follow a hint here better than one in the system prompt.
				if s := notes.Scripts(a.Query); len(s) > 0 && s[0] != "Latin" {
					return Result{Output: "No matching notes. The user's notes may be in another language: search again with the key words in English."}, nil
				}
				return Result{Output: "No matching notes."}, nil
			}
			var b strings.Builder
			var refs []Ref
			for _, h := range hits {
				written := "" // which alphabets the note uses, so "the Arabic note" can be answered
				excerpt := stripMarks(h.Snippet)
				if n, err := d.Notes.Get(ctx, h.NoteID); err == nil {
					written = strings.Join(notes.Scripts(n.Plain), ", ")
					// The index snippet is a few words and can stop just short of
					// the answer; give the passage around the match instead.
					if p := passage(n.Plain, a.Query, 420); p != "" {
						excerpt = p
					}
				}
				fmt.Fprintf(&b, "- id=%s title=%q folder=%q updated=%s written_in=%q\n  %s\n", h.NoteID, orUntitled(h.Title), h.Folder,
					editedAt(h.UpdatedAt), written, excerpt)
				refs = append(refs, Ref{NoteID: h.NoteID, Title: h.Title, Role: "found"})
			}
			b.WriteString("(Excerpts are partial. If the answer isn't in one, call read_note for the full text.)\n")
			return Result{Output: b.String(), Refs: refs}, nil
		},
	}
}

func readNote(d Deps) Tool {
	type in struct {
		ID string `json:"id"`
	}
	return Tool{
		Name: "read_note", Effect: Read, Egress: true,
		Description: "Read the full text of one note by id.",
		Params:      `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return "Read note " + noteLabel(ctx, d, a.ID)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			n, err := findNote(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			return Result{
				Output: fmt.Sprintf("Title: %s\nFolder: %s\nUpdated: %s\n\n%s",
					orUntitled(n.Title), n.Folder, time.UnixMilli(n.UpdatedAt).Format("2006-01-02 15:04"), n.Plain),
				Refs: []Ref{{NoteID: n.ID, Title: n.Title, Role: "read"}},
			}, nil
		},
	}
}

func listTasks(d Deps) Tool {
	type in struct {
		IncludeDone bool `json:"include_done"`
	}
	return Tool{
		Name: "list_tasks", Effect: Read, Egress: true,
		Description: "List the user's tasks with due dates and source notes.",
		Params:      `{"type":"object","properties":{"include_done":{"type":"boolean"}}}`,
		Describe:    func(context.Context, json.RawMessage) string { return "Look at your tasks" },
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, _ := args[in](raw)
			list, err := d.Tasks.List(ctx, a.IncludeDone)
			if err != nil {
				return Result{}, err
			}
			if len(list) == 0 {
				return Result{Output: "No tasks."}, nil
			}
			var b strings.Builder
			for _, t := range list {
				due := "no due date"
				if t.DueAt != nil {
					due = "due " + time.UnixMilli(*t.DueAt).Format("2006-01-02 15:04")
				}
				fmt.Fprintf(&b, "- id=%s %q %s done=%v note=%q\n", t.ID, t.Text, due, t.Done, t.NoteTitle)
			}
			return Result{Output: b.String()}, nil
		},
	}
}

func getSchedule(d Deps) Tool {
	return Tool{
		Name: "get_schedule", Effect: Read, Egress: true,
		Description: "Get the user's weekly schedule and calendar events for the next 7 days.",
		Params:      `{"type":"object","properties":{}}`,
		Describe:    func(context.Context, json.RawMessage) string { return "Look at your schedule" },
		Run: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			blocks, err := d.Schedule.List(ctx)
			if err != nil {
				return Result{}, err
			}
			now := time.Now()
			events, err := d.Schedule.Events(ctx, now, now.AddDate(0, 0, 7))
			if err != nil {
				return Result{}, err
			}
			var b strings.Builder
			b.WriteString("Weekly blocks:\n")
			for _, bl := range blocks {
				b.WriteString("- " + bl.String() + "\n")
			}
			b.WriteString("Calendar, next 7 days:\n")
			for _, e := range events {
				fmt.Fprintf(&b, "- %s %s–%s (%s)\n", e.Title, time.UnixMilli(e.StartAt).Format("Mon 2 Jan 15:04"),
					time.UnixMilli(e.EndAt).Format("15:04"), e.Source)
			}
			// "What's on tomorrow?" usually means to-dos too; models often ask
			// the schedule for it, so the answer is here either way.
			if d.Tasks != nil {
				if list, err := d.Tasks.List(ctx, false); err == nil {
					until := now.AddDate(0, 0, 7).UnixMilli()
					b.WriteString("Open tasks due in the next 7 days:\n")
					for _, t := range list {
						if t.DueAt != nil && *t.DueAt <= until {
							fmt.Fprintf(&b, "- %s (due %s)\n", t.Text, time.UnixMilli(*t.DueAt).Format("Mon 2 Jan"))
						}
					}
				}
			}
			return Result{Output: b.String()}, nil
		},
	}
}

func usageReport(d Deps) Tool {
	type in struct {
		Days int `json:"days"`
	}
	return Tool{
		Name: "usage_report", Effect: Read, Egress: true,
		Description: "Get the user's local usage and performance statistics (notes, tasks, search, assistant, latency).",
		Params:      `{"type":"object","properties":{"days":{"type":"integer","description":"period, default 30"}}}`,
		Describe:    func(context.Context, json.RawMessage) string { return "Build a usage report" },
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, _ := args[in](raw)
			r, err := d.Reports.Build(ctx, a.Days)
			if err != nil {
				return Result{}, err
			}
			return Result{Output: r.Markdown()}, nil
		},
	}
}

func createNote(d Deps) Tool {
	type in struct {
		Title   string `json:"title"`
		Content string `json:"content"`
		Folder  string `json:"folder"`
	}
	return Tool{
		Name: "create_note", Effect: Write,
		Description: "Create a note. Content is Markdown (headings, **bold**, lists, - [ ] tasks).",
		Params:      `{"type":"object","properties":{"title":{"type":"string"},"content":{"type":"string"},"folder":{"type":"string"}},"required":["title","content"]}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return fmt.Sprintf("Create note “%s”", a.Title)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			folder, _, choices := resolveFolder(ctx, d, a.Folder)
			if len(choices) > 1 {
				return Result{Output: ambiguousFolder(a.Folder, choices, "created")}, nil
			}
			n, err := d.Notes.CreateFromText(ctx, a.Title, a.Content, folder)
			if err != nil {
				return Result{}, err
			}
			return Result{
				Output: "Created note id=" + n.ID,
				Refs:   []Ref{{NoteID: n.ID, Title: n.Title, Role: "created"}},
				Undo:   func(ctx context.Context) error { return d.Notes.Delete(ctx, n.ID) },
			}, nil
		},
	}
}

func appendToNote(d Deps) Tool {
	type in struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	return Tool{
		Name: "append_to_note", Effect: Write,
		Description: "Add Markdown text to the end of an existing note.",
		Params:      `{"type":"object","properties":{"id":{"type":"string"},"text":{"type":"string"}},"required":["id","text"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return "Add to note " + noteLabel(ctx, d, a.ID)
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
			if err := d.Notes.Append(ctx, a.ID, a.Text); err != nil {
				return Result{}, err
			}
			return Result{
				Output: "Appended.",
				Refs:   []Ref{{NoteID: a.ID, Title: before.Title, Role: "changed"}},
				Undo: func(ctx context.Context) error {
					_, err := d.Notes.Save(ctx, before.ID, before.Title, before.Body)
					return err
				},
			}, nil
		},
	}
}

func moveNote(d Deps) Tool {
	type in struct {
		ID     string `json:"id"`
		Folder string `json:"folder"`
	}
	return Tool{
		Name: "move_note", Effect: Write,
		Description: "File a note under a folder. Use list_folders first and pass an existing folder's full path (e.g. School/Data Structures); a bare name that matches one existing folder is resolved to it. A new folder is created only if nothing matches. Empty folder unfiles it.",
		Params:      `{"type":"object","properties":{"id":{"type":"string"},"folder":{"type":"string"}},"required":["id","folder"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			path, isNew, choices := resolveFolder(ctx, d, a.Folder)
			if len(choices) > 1 {
				return fmt.Sprintf("Move %s to “%s” (matches %d folders, so nothing will move)", noteLabel(ctx, d, a.ID), a.Folder, len(choices))
			}
			if path == "" {
				return fmt.Sprintf("Move %s out of its folder", noteLabel(ctx, d, a.ID))
			}
			if isNew {
				return fmt.Sprintf("Move %s to a new folder, %s", noteLabel(ctx, d, a.ID), path)
			}
			return fmt.Sprintf("Move %s to %s", noteLabel(ctx, d, a.ID), path)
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
			path, isNew, choices := resolveFolder(ctx, d, a.Folder)
			if len(choices) > 1 {
				return Result{Output: ambiguousFolder(a.Folder, choices, "moved")}, nil
			}
			if err := d.Notes.Move(ctx, a.ID, path); err != nil {
				return Result{}, err
			}
			out := "Moved to " + path + "."
			if isNew {
				out = "No folder matched, so a new folder was created: " + path + "."
			}
			return Result{
				Output: out,
				Refs:   []Ref{{NoteID: a.ID, Title: before.Title, Role: "changed"}},
				Undo: func(ctx context.Context) error {
					if err := d.Notes.Move(ctx, a.ID, before.Folder); err != nil {
						return err
					}
					if isNew { // undoing shouldn't leave the folder it made behind
						removeIfEmpty(ctx, d, path)
					}
					return nil
				},
			}, nil
		},
	}
}

func listFolders(d Deps) Tool {
	return Tool{
		Name: "list_folders", Effect: Read, // folder names only, no note content
		Description: "List the user's folders (full paths, nested with slashes) and how many notes each holds. Use before filing or creating notes.",
		Params:      `{"type":"object","properties":{}}`,
		Describe:    func(context.Context, json.RawMessage) string { return "List folders" },
		Run: func(ctx context.Context, _ json.RawMessage) (Result, error) {
			folders, err := d.Notes.Folders(ctx)
			if err != nil {
				return Result{}, err
			}
			if len(folders) == 0 {
				return Result{Output: "No folders yet."}, nil
			}
			var b strings.Builder
			for _, f := range folders {
				fmt.Fprintf(&b, "- %s (%d notes)\n", f.Name, f.Count)
			}
			return Result{Output: b.String()}, nil
		},
	}
}

// resolveFolder maps what the model asked for to an existing folder when
// it clearly means one: same path ignoring case, or a bare name that is the
// last part of exactly one folder ("Linear Algebra" → "School/Linear Algebra").
// isNew reports that nothing matched and the path will be created.
//
// When the name matches more than one folder by its last part (School/Math
// and Work/Math for "Math"), choices lists them and nothing should happen:
// guessing, or making a third "Math", is worse than asking.
func resolveFolder(ctx context.Context, d Deps, name string) (path string, isNew bool, choices []string) {
	name = notes.CleanPath(name)
	if name == "" {
		return "", false, nil
	}
	folders, err := d.Notes.Folders(ctx)
	if err != nil {
		return name, false, nil
	}
	var byBase []string
	for _, f := range folders {
		if strings.EqualFold(f.Name, name) {
			return f.Name, false, nil
		}
		if base := f.Name[strings.LastIndex(f.Name, "/")+1:]; strings.EqualFold(base, name) {
			byBase = append(byBase, f.Name)
		}
	}
	switch len(byBase) {
	case 0:
		return name, true, nil
	case 1:
		return byBase[0], false, nil
	}
	return name, false, byBase
}

func ambiguousFolder(name string, choices []string, verb string) string {
	return fmt.Sprintf("“%s” matches more than one folder: %s. Nothing was %s. Ask the user which one they mean, then use its full path.",
		name, strings.Join(choices, ", "), verb)
}

func removeIfEmpty(ctx context.Context, d Deps, path string) {
	folders, err := d.Notes.Folders(ctx)
	if err != nil {
		return
	}
	for _, f := range folders {
		if f.Name == path && f.Count == 0 {
			d.Notes.DeleteFolder(ctx, path)
		}
		if strings.HasPrefix(f.Name, path+"/") {
			return // it has subfolders now; leave it
		}
	}
}

func addTask(d Deps) Tool {
	type in struct {
		Text   string `json:"text"`
		Due    string `json:"due"`
		NoteID string `json:"note_id"`
	}
	return Tool{
		Name: "add_task", Effect: Write,
		Description: "Add a task. 'due' is ISO 8601 (date or date-time), optional.",
		Params:      `{"type":"object","properties":{"text":{"type":"string"},"due":{"type":"string"},"note_id":{"type":"string"}},"required":["text"]}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if a.Due != "" {
				return fmt.Sprintf("Add task “%s” due %s", a.Text, a.Due)
			}
			return fmt.Sprintf("Add task “%s”", a.Text)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			due, err := parseISO(a.Due)
			if err != nil {
				return Result{}, err
			}
			t, err := d.Tasks.Add(ctx, a.Text, due, a.NoteID, tasks.SourceAgent)
			if err != nil {
				return Result{}, err
			}
			return Result{
				Output: "Added task id=" + t.ID,
				Undo:   func(ctx context.Context) error { return d.Tasks.Delete(ctx, t.ID) },
			}, nil
		},
	}
}

func completeTask(d Deps) Tool {
	type in struct {
		ID string `json:"id"`
	}
	return Tool{
		Name: "complete_task", Effect: Write,
		Description: "Mark a task as done, by its id from list_tasks (its exact text also works if only one open task matches).",
		Params:      `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`,
		Describe:    func(context.Context, json.RawMessage) string { return "Mark a task done" },
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			t, err := findTask(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			a.ID = t.ID
			if err := d.Tasks.SetDone(ctx, a.ID, true); err != nil {
				return Result{}, err
			}
			return Result{
				Output: fmt.Sprintf("Marked “%s” done.", t.Text),
				Undo:   func(ctx context.Context) error { return d.Tasks.SetDone(ctx, a.ID, false) },
			}, nil
		},
	}
}

func deleteNote(d Deps) Tool {
	type in struct {
		ID string `json:"id"`
	}
	return Tool{
		Name: "delete_note", Effect: Destructive,
		Description: "Delete a note. Always requires the user's approval.",
		Params:      `{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			return "Delete note " + noteLabel(ctx, d, a.ID)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			n, err := findNote(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			a.ID = n.ID
			if err := d.Notes.Delete(ctx, a.ID); err != nil {
				return Result{}, err
			}
			return Result{
				Output: fmt.Sprintf("Deleted “%s”.", orUntitled(n.Title)),
				Undo:   func(ctx context.Context) error { return d.Notes.Restore(ctx, a.ID) },
			}, nil
		},
	}
}

func noteLabel(ctx context.Context, d Deps, id string) string {
	if n, err := findNote(ctx, d, id); err == nil {
		return "“" + orUntitled(n.Title) + "”"
	}
	return "(unknown note)"
}

func orUntitled(title string) string {
	if strings.TrimSpace(title) == "" {
		return "Untitled"
	}
	return title
}

func stripMarks(s string) string {
	return strings.NewReplacer("\x02", "", "\x03", "").Replace(s)
}

func parseISO(s string) (*tasks.When, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return &tasks.When{At: t, HasTime: true}, nil
		}
	}
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return &tasks.When{At: t}, nil
	}
	return nil, fmt.Errorf("due must be ISO 8601, got %q", s)
}
