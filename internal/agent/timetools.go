package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"thynote/internal/tasks"
)

// Task and schedule tools. They answer in the shape the question has
// ("overdue", "today", "tomorrow"…), with every date already worked out
// relative to now, and say what they left out. The model reads the answer
// back; it never has to compare dates itself.

// clock is the time tools see; tests pin it.
var clock = time.Now

func listTasks(d Deps) Tool {
	type in struct {
		When        string `json:"when"`
		Text        string `json:"text"`
		IncludeDone bool   `json:"include_done"`
		Limit       int    `json:"limit"`
	}
	return Tool{
		Name: "list_tasks", Effect: Read, Egress: true,
		Covers: []string{"task", "tasks", "todo", "todos", "to-do", "due", "overdue", "deadline", "deadlines", "reminder", "reminders", "remind"},
		Description: "List the user's tasks grouped by when they're due (overdue, today, tomorrow, this week, next week, later, no date), each with its due date already worked out. " +
			`'when' narrows it to a time: "overdue", "soon" or ` + spanHint + ".",
		Params: `{"type":"object","properties":{` +
			`"when":{"type":"string","description":"only tasks due then, in words (e.g. \"overdue\", \"today\", \"this week\", \"next 3 days\"); omit for all"},` +
			`"text":{"type":"string","description":"only tasks whose text has these words"},` +
			`"include_done":{"type":"boolean","description":"also list finished tasks"},` +
			`"limit":{"type":"integer","description":"default 30"}}}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if a.When != "" {
				return "Look at your tasks due " + a.When
			}
			return "Look at your tasks"
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			now := clock()
			span, err := parseSpan(a.When, now, future)
			if err != nil {
				return Result{}, err
			}
			if a.Limit <= 0 || a.Limit > 100 {
				a.Limit = 30
			}
			all, err := d.Tasks.List(ctx, true)
			if err != nil {
				return Result{}, err
			}
			return Result{Output: taskReport(all, span, a.Text, a.IncludeDone, a.Limit, now)}, nil
		},
	}
}

// taskReport is list_tasks' answer.
func taskReport(all []tasks.Task, span Span, text string, includeDone bool, limit int, now time.Time) string {
	if len(all) == 0 {
		return "The user has no tasks."
	}
	overdueOnly := span.Label == overdueLabel
	var open, done, undated int
	var picked []tasks.Task
	for _, t := range all {
		if t.Done {
			done++
		} else {
			open++
			if t.DueAt == nil {
				undated++
			}
		}
		if t.Done && !includeDone {
			continue
		}
		if text != "" && !hasWords(t.Text, text) {
			continue
		}
		if !span.Open() {
			if t.DueAt == nil {
				continue
			}
			due := time.UnixMilli(*t.DueAt)
			if overdueOnly {
				if t.Done || !isOverdue(t, now) {
					continue
				}
			} else if !span.Contains(due) {
				continue
			}
		}
		picked = append(picked, t)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Now: %s.\n", now.Format("Mon 2 Jan 2006, 15:04"))
	scope := "Tasks"
	switch {
	case overdueOnly:
		scope = "Overdue tasks"
	case !span.Open():
		scope += " due " + span.Label
	}
	if text != "" {
		scope += fmt.Sprintf(" matching %q", text)
	}
	if len(picked) == 0 && text != "" {
		// The words may be a sentence ("I emailed the landlord"), not task
		// text: show the tasks that share words with it.
		if near := closestTasks(all, text, 5); len(near) > 0 {
			fmt.Fprintf(&b, "No task contains all of %q. These share words with it:\n", text)
			for _, t := range near {
				b.WriteString(taskLine(t, now) + "\n")
			}
			return b.String()
		}
		// Words that match nothing at all ("check that off"): the tasks
		// themselves are the useful answer, so the model can pick one.
		if span.Open() {
			fmt.Fprintf(&b, "No task matches %q. All the user's tasks:\n", text)
			for i, t := range all {
				if i == limit {
					fmt.Fprintf(&b, "…and %d more.\n", len(all)-limit)
					break
				}
				b.WriteString(taskLine(t, now) + "\n")
			}
			return b.String()
		}
	}
	if len(picked) == 0 {
		fmt.Fprintf(&b, "No %s. ", strings.ToLower(scope[:1])+scope[1:])
		fmt.Fprintf(&b, "The user has %d open task(s) in all", open)
		if next := nextDue(all, now); next != nil {
			fmt.Fprintf(&b, "; the next one due is %q, %s", next.Text, dueText(*next, now))
		}
		b.WriteString(".\n")
		// Show the finished ones that fit, or "unmark the milk task" finds
		// nothing: small models don't follow a hint to call again.
		if !includeDone && done > 0 {
			var finished []string
			for _, t := range all {
				if len(finished) < limit && t.Done && (text == "" || hasWords(t.Text, text)) && (span.Open() || t.DueAt != nil && span.Contains(time.UnixMilli(*t.DueAt))) {
					finished = append(finished, taskLine(t, now))
				}
			}
			if len(finished) > 0 {
				b.WriteString("\nFinished tasks (normally hidden):\n" + strings.Join(finished, "\n") + "\n")
			}
		}
		return b.String()
	}
	fmt.Fprintf(&b, "%s: %d of %d open task(s).\n", scope, countOpen(picked), open)

	groups := map[string][]string{}
	shown := 0
	for _, t := range picked {
		if shown == limit {
			break
		}
		g := taskGroup(t, now)
		groups[g] = append(groups[g], taskLine(t, now))
		shown++
	}
	for _, g := range groupOrder {
		if lines, ok := groups[g]; ok {
			b.WriteString("\n" + groupTitle(g, now) + ":\n" + strings.Join(lines, "\n") + "\n")
		}
	}
	if more := len(picked) - shown; more > 0 {
		fmt.Fprintf(&b, "\n…and %d more not shown (raise limit, up to 100).\n", more)
	}
	var notes []string
	if !span.Open() && undated > 0 {
		notes = append(notes, fmt.Sprintf("%d open task(s) have no due date and aren't included", undated))
	}
	if !includeDone && done > 0 {
		notes = append(notes, fmt.Sprintf("%d finished task(s) are hidden (include_done shows them)", done))
	}
	if len(notes) > 0 {
		b.WriteString("\n(" + strings.Join(notes, "; ") + ".)\n")
	}
	return b.String()
}

var groupOrder = []string{"overdue", "today", "tomorrow", "week", "nextweek", "later", "nodate", "done"}

func groupTitle(g string, now time.Time) string {
	switch g {
	case "overdue":
		return "Overdue"
	case "today":
		return "Due today (" + now.Format("Mon 2 Jan") + ")"
	case "tomorrow":
		return "Due tomorrow (" + now.AddDate(0, 0, 1).Format("Mon 2 Jan") + ")"
	case "week":
		return "Later this week (until Sunday)"
	case "nextweek":
		return "Next week"
	case "later":
		return "Later"
	case "nodate":
		return "No due date"
	}
	return "Finished"
}

func taskGroup(t tasks.Task, now time.Time) string {
	switch {
	case t.Done:
		return "done"
	case t.DueAt == nil:
		return "nodate"
	case isOverdue(t, now):
		return "overdue"
	}
	due := time.UnixMilli(*t.DueAt)
	days := daysBetween(now, due)
	thisWeek := week(now, 0, "")
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "tomorrow"
	case thisWeek.Contains(due):
		return "week"
	case week(now, 1, "").Contains(due):
		return "nextweek"
	}
	return "later"
}

// isOverdue: a date-only task is overdue from the day after it's due; a
// timed one from that moment.
func isOverdue(t tasks.Task, now time.Time) bool {
	if t.DueAt == nil || t.Done {
		return false
	}
	due := time.UnixMilli(*t.DueAt)
	if t.HasTime {
		return due.Before(now)
	}
	return daysBetween(now, due) < 0
}

// dueText: "due Tue 17 Nov 09:00 (in 3 days)", "was due Thu 12 Nov (2 days ago)".
func dueText(t tasks.Task, now time.Time) string {
	if t.DueAt == nil {
		return "no due date"
	}
	due := time.UnixMilli(*t.DueAt)
	date := due.Format("Mon 2 Jan")
	if due.Year() != now.Year() {
		date = due.Format("Mon 2 Jan 2006")
	}
	if t.HasTime {
		date += due.Format(" 15:04")
	}
	if isOverdue(t, now) {
		return "was due " + date + " (" + relDay(due, now) + ")"
	}
	return "due " + date + " (" + relDay(due, now) + ")"
}

func taskLine(t tasks.Task, now time.Time) string {
	line := fmt.Sprintf("- %q · %s", t.Text, dueText(t, now))
	if t.Done {
		line += " · done"
	}
	if t.NoteTitle != "" {
		line += fmt.Sprintf(" · from note %q", t.NoteTitle)
	}
	return line + " · id=" + t.ID
}

func countOpen(list []tasks.Task) int {
	n := 0
	for _, t := range list {
		if !t.Done {
			n++
		}
	}
	return n
}

func nextDue(all []tasks.Task, now time.Time) *tasks.Task {
	var best *tasks.Task
	for i, t := range all {
		if t.Done || t.DueAt == nil || isOverdue(t, now) {
			continue
		}
		if best == nil || *t.DueAt < *best.DueAt {
			best = &all[i]
		}
	}
	return best
}

// hasWords reports whether text has every word of query, ignoring case.
func hasWords(text, query string) bool {
	text = strings.ToLower(text)
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(text, strings.Trim(w, `"'.,`)) {
			return false
		}
	}
	return true
}

func getSchedule(d Deps) Tool {
	type in struct {
		When string `json:"when"`
	}
	return Tool{
		Name: "get_schedule", Effect: Read, Egress: true,
		Covers: []string{"schedule", "calendar", "agenda", "timetable"},
		Description: "Get the user's calendar events, weekly routine and tasks due for a time (default: the next 7 days), grouped by day. " +
			"'when' is " + spanHint + ".",
		Params:   `{"type":"object","properties":{"when":{"type":"string","description":"the time to show, in words (e.g. \"today\", \"tomorrow\", \"Friday\", \"next week\"); default the next 7 days"}}}`,
		Describe: func(context.Context, json.RawMessage) string { return "Look at your schedule" },
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, _ := args[in](raw)
			now := clock()
			span, err := parseSpan(a.When, now, future)
			if err != nil {
				return Result{}, err
			}
			if span.Open() {
				span = ahead(now, 7, "day")
			}
			// Open-ended phrases ("before Friday", "since Monday") get a
			// sensible other end; the calendar is read 3 months at most.
			if span.From.IsZero() {
				span.From = midnight(now)
			}
			if span.To.IsZero() || span.To.Sub(span.From) > 92*24*time.Hour {
				span.To = span.From.AddDate(0, 0, 92)
			}
			return scheduleReport(ctx, d, span, now)
		},
	}
}

func scheduleReport(ctx context.Context, d Deps, span Span, now time.Time) (Result, error) {
	blocks, err := d.Schedule.List(ctx)
	if err != nil {
		return Result{}, err
	}
	events, err := d.Schedule.Events(ctx, span.From, span.To)
	if err != nil {
		return Result{}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Now: %s. Showing %s.\n\nCalendar events:\n", now.Format("Mon 2 Jan 2006, 15:04"), span.Label)
	if len(events) == 0 {
		b.WriteString("- none\n")
	}
	lastDay := ""
	for _, e := range events {
		start, end := time.UnixMilli(e.StartAt), time.UnixMilli(e.EndAt)
		if day := dayName(start, now); day != lastDay {
			fmt.Fprintf(&b, "%s:\n", day)
			lastDay = day
		}
		fmt.Fprintf(&b, "- %s–%s %s (%s)\n", start.Format("15:04"), end.Format("15:04"), e.Title, e.Source)
	}

	// The weekly routine, for the weekdays the span covers.
	days := map[time.Weekday]string{}
	for t := midnight(span.From); t.Before(span.To) && len(days) < 7; t = t.AddDate(0, 0, 1) {
		days[t.Weekday()] = dayName(t, now)
	}
	b.WriteString("\nWeekly routine (repeats every week) on those days:\n")
	n := 0
	for _, bl := range blocks {
		if day, ok := days[time.Weekday(bl.Weekday)]; ok {
			if len(days) < 7 {
				fmt.Fprintf(&b, "- %s: %s %02d:%02d–%02d:%02d\n", day, bl.Title, bl.StartMin/60, bl.StartMin%60, bl.EndMin/60, bl.EndMin%60)
			} else {
				b.WriteString("- " + bl.String() + "\n")
			}
			n++
		}
	}
	if n == 0 {
		b.WriteString("- none\n")
	}

	if d.Tasks != nil {
		if list, err := d.Tasks.List(ctx, false); err == nil {
			b.WriteString("\nOpen tasks due then:\n")
			n := 0
			for _, t := range list {
				if t.DueAt != nil && (span.Contains(time.UnixMilli(*t.DueAt)) || (isOverdue(t, now) && span.Contains(now))) {
					fmt.Fprintf(&b, "- %q · %s\n", t.Text, dueText(t, now))
					n++
				}
			}
			if n == 0 {
				b.WriteString("- none\n")
			}
		}
	}
	return Result{Output: b.String()}, nil
}

// parseDue reads a due date: ISO 8601, or words the way task lines are
// read ("friday 3pm", "in 3 days", "20 nov"). "" is no date.
func parseDue(d Deps, s string) (*tasks.When, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	if w, err := parseISO(s); err == nil {
		return w, nil
	}
	if w, ok := d.Tasks.ParseDate(s); ok {
		return &w, nil
	}
	if sp, err := parseSpan(s, clock(), future); err == nil && !sp.From.IsZero() {
		return &tasks.When{At: midnight(sp.From)}, nil
	}
	return nil, fmt.Errorf(`couldn't read the due date %q. Use a date like 2026-11-20 or 2026-11-20T15:00, or words like "tomorrow", "friday 3pm", "in 3 days"`, s)
}

func whenText(w *tasks.When) string {
	if w == nil {
		return "no due date"
	}
	ms := w.At.UnixMilli()
	return dueText(tasks.Task{DueAt: &ms, HasTime: w.HasTime}, clock())
}

func addTask(d Deps) Tool {
	type in struct {
		Text   string `json:"text"`
		Due    string `json:"due"`
		NoteID string `json:"note_id"`
	}
	return Tool{
		Name: "add_task", Effect: Write,
		// The wording here is measured: small models are sensitive to the tool
		// list (a clearer description cost the translate eval every run). What
		// add_task can't do is said when it's misused, in Run.
		Description: `Add a task. 'due' is optional: a date (2026-11-20, 2026-11-20T15:00) or words ("tomorrow", "friday 3pm", "in 3 days").`,
		Params:      `{"type":"object","properties":{"text":{"type":"string"},"due":{"type":"string"},"note_id":{"type":"string"}},"required":["text"]}`,
		Describe: func(_ context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			if w, err := parseDue(d, a.Due); err == nil && w != nil {
				return fmt.Sprintf("Add task “%s”, %s", a.Text, whenText(w))
			}
			return fmt.Sprintf("Add task “%s”", a.Text)
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			if asksForNote(requestText(ctx)) {
				return Result{}, errors.New(`no task was added: the user asked for this in the note. Call append_to_note with one line per item, like "- [ ] Cook the rice today"; those lines show on the Tasks page by themselves`)
			}
			due, err := parseDue(d, a.Due)
			if err != nil {
				return Result{}, err
			}
			t, err := d.Tasks.Add(ctx, a.Text, due, a.NoteID, tasks.SourceAgent)
			if err != nil {
				return Result{}, err
			}
			var w *tasks.When
			if t.DueAt != nil {
				w = &tasks.When{At: time.UnixMilli(*t.DueAt), HasTime: t.HasTime}
			}
			return Result{
				Output: fmt.Sprintf("Added task “%s”, %s, to the Tasks page. No note was changed. id=%s", t.Text, whenText(w), t.ID),
				Undo:   func(ctx context.Context) error { return d.Tasks.Delete(ctx, t.ID) },
			}, nil
		},
	}
}

// updateTask changes one task: done or not, its text, its due date, or
// deletes it. Tasks found in a note's text belong to that line, so only
// ticking them works here; the rest is done by editing the note.
func updateTask(d Deps) Tool {
	type in struct {
		ID     string `json:"id"`
		Done   *bool  `json:"done"`
		Text   string `json:"text"`
		Due    string `json:"due"`
		Delete bool   `json:"delete"`
	}
	return Tool{
		Name: "update_task", Effect: Write,
		Description: "Change one task: mark it done (done=true) or not done (done=false), change its text or due date, or delete it (delete=true). " +
			`Pass its id from list_tasks (words from its text also work if only one task matches). 'due' takes a date or words like "friday"; "none" removes it.`,
		Params: `{"type":"object","properties":{"id":{"type":"string"},"done":{"type":"boolean"},"text":{"type":"string","description":"new text"},` +
			`"due":{"type":"string","description":"new due date"},"delete":{"type":"boolean"}},"required":["id"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			named(&a.ID, &a.Text)
			label := "a task"
			if t, _, err := taskToUpdate(ctx, d, a.ID, a.Delete); err == nil {
				label = "“" + t.Text + "”"
			}
			switch {
			case a.Delete:
				return "Delete task " + label
			case a.Done != nil && *a.Done:
				return "Mark " + label + " done"
			case a.Done != nil:
				return "Mark " + label + " not done"
			}
			return "Change task " + label
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			named(&a.ID, &a.Text)
			t, matchedBy, err := taskToUpdate(ctx, d, a.ID, a.Delete)
			if err != nil {
				return Result{}, err
			}
			noteID, fp, extracted, _ := d.Tasks.Origin(ctx, t.ID)
			if extracted && (a.Delete || a.Text != "" || a.Due != "") {
				return Result{Output: fmt.Sprintf("“%s” comes from a line in the note %q, so it can only be ticked here. "+
					"To change or remove it, edit that line in the note (read_note, then replace_in_note).", t.Text, t.NoteTitle)}, nil
			}

			if a.Delete {
				if t.Source == tasks.SourceSuggested {
					if err := d.Tasks.Dismiss(ctx, t.ID); err != nil {
						return Result{}, err
					}
					return Result{Output: fmt.Sprintf("Removed the suggested task “%s”.", t.Text)}, nil
				}
				if err := d.Tasks.Delete(ctx, t.ID); err != nil {
					return Result{}, err
				}
				return Result{
					Output: fmt.Sprintf("Deleted task “%s”.", t.Text),
					Undo:   func(ctx context.Context) error { return d.Tasks.Reinsert(ctx, t) },
				}, nil
			}

			var did []string
			var undos []func(context.Context) error
			if a.Done != nil && *a.Done != t.Done {
				if err := setDone(ctx, d, t.ID, noteID, fp, extracted, *a.Done); err != nil {
					return Result{}, err
				}
				was := t.Done
				undos = append(undos, func(ctx context.Context) error { return setDone(ctx, d, t.ID, noteID, fp, extracted, was) })
				if *a.Done {
					did = append(did, "marked it done")
				} else {
					did = append(did, "marked it not done")
				}
			}
			if a.Text != "" || a.Due != "" {
				var due *tasks.When
				clear := strings.EqualFold(strings.TrimSpace(a.Due), "none")
				if !clear {
					if due, err = parseDue(d, a.Due); err != nil {
						return Result{}, err
					}
				}
				if err := d.Tasks.Edit(ctx, t.ID, a.Text, due, clear); err != nil {
					return Result{}, err
				}
				old := t
				undos = append(undos, func(ctx context.Context) error {
					var w *tasks.When
					if old.DueAt != nil {
						w = &tasks.When{At: time.UnixMilli(*old.DueAt), HasTime: old.HasTime}
					}
					return d.Tasks.Edit(ctx, old.ID, old.Text, w, w == nil)
				})
				if a.Text != "" {
					did = append(did, fmt.Sprintf("changed the text to “%s”", strings.TrimSpace(a.Text)))
				}
				switch {
				case clear:
					did = append(did, "removed the due date")
				case due != nil:
					did = append(did, fmt.Sprintf("made it %s (was %s)", whenText(due), dueText(old, clock())))
				}
			}
			if len(did) == 0 {
				return Result{Output: fmt.Sprintf("Nothing to change on “%s”: pass done, text, due or delete.", t.Text)}, nil
			}
			return Result{
				Output: fmt.Sprintf("Task “%s”%s: %s.", t.Text, matchedBy, strings.Join(did, ", ")),
				Undo: func(ctx context.Context) error {
					for i := len(undos) - 1; i >= 0; i-- {
						if err := undos[i](ctx); err != nil {
							return err
						}
					}
					return nil
				},
			}, nil
		},
	}
}

// setDone ticks a task and, if it came from a checkbox, that checkbox in
// its note too (like the task list does), so the two never disagree.
func setDone(ctx context.Context, d Deps, id, noteID, fp string, extracted, done bool) error {
	if err := d.Tasks.SetDone(ctx, id, done); err != nil {
		return err
	}
	if extracted && noteID != "" && d.Notes != nil {
		_, err := d.Notes.SetChecked(ctx, noteID, func(line string) bool { return d.Tasks.MatchesLine(line, fp) }, done)
		return err
	}
	return nil
}

// named repairs an update_task call with no id: models put the task's
// description in "text" ({"text":"I emailed the landlord","done":true}).
// Without an id nothing can be reworded, so the text names the task.
func named(id, text *string) {
	if strings.TrimSpace(*id) == "" && *text != "" {
		*id, *text = *text, ""
	}
}

// taskToUpdate is the task an update_task call means. Its id or exact
// words first; else the task that clearly matches the model's words ("I
// emailed the landlord"); else, when those share no word with any task
// ("unmark"), the one that clearly matches the user's own message. Never a
// guess for deleting: everything else can be undone, and the reply names
// the task (matchedBy).
func taskToUpdate(ctx context.Context, d Deps, ref string, deleting bool) (tasks.Task, string, error) {
	t, err := findTask(ctx, d, ref)
	if err == nil || deleting {
		return t, "", err
	}
	all, _ := d.Tasks.List(ctx, true)
	if m, ok := clearMatch(all, ref); ok {
		return m, fmt.Sprintf(" (the task that best matches %q)", ref), nil
	}
	if rankTasks(all, ref) == nil {
		if m, ok := clearMatch(all, userPrompt(ctx)); ok {
			return m, " (the task that best matches the user's message)", nil
		}
	}
	return tasks.Task{}, "", err
}
