package agent

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/search"
	"thynote/internal/store"
	"thynote/internal/tasks"
)

func fullDeps(t *testing.T) (Deps, *notes.Service, *tasks.Service) {
	d, ns, ts, _ := fullDepsDB(t)
	return d, ns, ts
}

func fullDepsDB(t *testing.T) (Deps, *notes.Service, *tasks.Service, *sql.DB) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ns, ts := notes.NewService(db), tasks.NewService(db, true)
	return Deps{
		Notes: ns, Tasks: ts, Schedule: schedule.NewService(db),
		Search: search.NewService(db, nil, func() search.Embedding { return search.Embedding{} }),
	}, ns, ts, db
}

func task(text string, due time.Time, hasTime, done bool) tasks.Task {
	ms := due.UnixMilli()
	t := tasks.Task{ID: text, Text: text, HasTime: hasTime, Done: done}
	if !due.IsZero() {
		t.DueAt = &ms
	}
	return t
}

func TestTaskReportGroupsAndSaysWhatsLeftOut(t *testing.T) {
	all := []tasks.Task{
		task("Pay rent", d(2026, 11, 12), false, false),
		task("Call plumber", spanNow.Add(-time.Hour), true, false), // earlier today, timed: overdue
		task("Buy milk", d(2026, 11, 14), false, false),            // today, no time: not overdue yet
		task("Send invoice", d(2026, 11, 15), false, false),
		task("Dentist", d(2026, 11, 17), false, false),
		task("Renew passport", d(2026, 12, 20), false, false),
		task("Water plants", time.Time{}, false, false),
		task("Return book", d(2026, 11, 10), false, true),
	}
	out := taskReport(all, Span{}, "", false, 30, spanNow)
	for _, want := range []string{
		"Overdue:\n- \"Pay rent\" · was due Thu 12 Nov (2 days ago)",
		"- \"Call plumber\" · was due Sat 14 Nov 14:00 (today)",
		"Due today (Sat 14 Nov):\n- \"Buy milk\"",
		"Due tomorrow (Sun 15 Nov):\n- \"Send invoice\"",
		"Next week:\n- \"Dentist\" · due Tue 17 Nov (in 3 days)",
		"Later:\n- \"Renew passport\"",
		"No due date:\n- \"Water plants\"",
		"1 finished task(s) are hidden",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Return book") {
		t.Error("finished task shown")
	}

	overdue, _ := parseSpan("overdue", spanNow, future)
	out = taskReport(all, overdue, "", false, 30, spanNow)
	if !strings.Contains(out, "Pay rent") || !strings.Contains(out, "Call plumber") || strings.Contains(out, "Buy milk") {
		t.Errorf("overdue:\n%s", out)
	}

	next3, _ := parseSpan("next 3 days", spanNow, future)
	out = taskReport(all, next3, "", false, 30, spanNow)
	if !strings.Contains(out, "Dentist") || strings.Contains(out, "passport") || !strings.Contains(out, "1 open task(s) have no due date") {
		t.Errorf("next 3 days:\n%s", out)
	}

	// Nothing due: says so, and what's next.
	tomorrowOnly := []tasks.Task{task("Renew passport", d(2026, 12, 20), false, false)}
	tm, _ := parseSpan("tomorrow", spanNow, future)
	out = taskReport(tomorrowOnly, tm, "", false, 30, spanNow)
	if !strings.Contains(out, "No tasks due tomorrow") || !strings.Contains(out, "next one due is \"Renew passport\"") {
		t.Errorf("empty:\n%s", out)
	}
}

func TestUpdateTask(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := context.Background()
	milk, _ := ts.Add(ctx, "Buy milk", nil, "", tasks.SourceManual)
	run := func(js string) Result {
		t.Helper()
		res, err := updateTask(d).Run(ctx, json.RawMessage(js))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	get := func() tasks.Task {
		t.Helper()
		got, err := findTask(ctx, d, milk.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	// Done, by words, then reopened by words (only a finished one matches).
	run(`{"id":"milk","done":true}`)
	if !get().Done {
		t.Fatal("not done")
	}
	run(`{"id":"milk","done":false}`)
	if get().Done {
		t.Fatal("not reopened")
	}

	// Reword and reschedule in words; undo puts both back.
	res := run(`{"id":"` + milk.ID + `","text":"Buy oat milk","due":"in 3 days"}`)
	got := get()
	want := midnight(time.Now()).AddDate(0, 0, 3)
	if got.Text != "Buy oat milk" || got.DueAt == nil || !time.UnixMilli(*got.DueAt).Equal(want) {
		t.Fatalf("%+v (%s)", got, res.Output)
	}
	if !strings.Contains(res.Output, "in 3 days") {
		t.Errorf("output doesn't say the date: %s", res.Output)
	}
	if err := res.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Text != "Buy milk" || got.DueAt != nil {
		t.Fatalf("undo: %+v", got)
	}

	// Delete, and undo brings it back.
	res = run(`{"id":"` + milk.ID + `","delete":true}`)
	if _, err := findTask(ctx, d, milk.ID); err == nil {
		t.Fatal("not deleted")
	}
	res.Undo(ctx)
	if get().Text != "Buy milk" {
		t.Fatal("undo delete")
	}
}

func TestUpdateTaskFromANoteOnlyTicks(t *testing.T) {
	d, ns, ts := fullDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Chores", "- [ ] fix the fence", "")
	if err := ts.SyncNote(ctx, n.ID, mustGet(t, ns, n.ID).Plain); err != nil {
		t.Fatal(err)
	}
	res, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"fence","delete":true}`))
	if err != nil || !strings.Contains(res.Output, "comes from a line in the note") {
		t.Fatalf("%v %s", err, res.Output)
	}
	// Ticking it ticks the checkbox in the note too.
	if _, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"fence","done":true}`)); err != nil {
		t.Fatal(err)
	}
	if body := mustGet(t, ns, n.ID).Body; !strings.Contains(body, `"checked":true`) {
		t.Fatalf("checkbox not ticked: %s", body)
	}
}

func TestAddTaskReadsDueWords(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := context.Background()
	res, err := addTask(d).Run(ctx, json.RawMessage(`{"text":"call the bank","due":"in 3 days"}`))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := ts.List(ctx, false)
	want := midnight(time.Now()).AddDate(0, 0, 3)
	if len(list) != 1 || list[0].DueAt == nil || !time.UnixMilli(*list[0].DueAt).Equal(want) {
		t.Fatalf("%+v (%s)", list, res.Output)
	}
	if _, err := addTask(d).Run(ctx, json.RawMessage(`{"text":"x","due":"when pigs fly"}`)); err == nil {
		t.Fatal("nonsense due accepted")
	}
}

func TestScheduleForTomorrowShowsOnlyTomorrow(t *testing.T) {
	d, _, _ := fullDeps(t)
	ctx := context.Background()
	now := time.Now()
	d.Schedule.Put(ctx, schedule.Block{Title: "Gym", Weekday: int(now.Weekday()), StartMin: 1080, EndMin: 1140})
	d.Schedule.Put(ctx, schedule.Block{Title: "Chemistry lab", Weekday: int(now.AddDate(0, 0, 1).Weekday()), StartMin: 540, EndMin: 660})
	res, err := getSchedule(d).Run(ctx, json.RawMessage(`{"when":"tomorrow"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Output, "Chemistry lab 09:00–11:00") || strings.Contains(res.Output, "Gym") {
		t.Fatalf("%s", res.Output)
	}
	// Default: the next 7 days, both.
	res, _ = getSchedule(d).Run(ctx, json.RawMessage(`{}`))
	if !strings.Contains(res.Output, "Gym") || !strings.Contains(res.Output, "Chemistry") {
		t.Fatalf("%s", res.Output)
	}
	if _, err := getSchedule(d).Run(ctx, json.RawMessage(`{"when":"whenever"}`)); err == nil {
		t.Fatal("nonsense accepted")
	}
}

func TestNotesByEditTime(t *testing.T) {
	d, ns, _, db := fullDepsDB(t)
	ctx := context.Background()
	old, _ := ns.CreateFromText(ctx, "Groceries", "eggs and lemons", "")
	ns.CreateFromText(ctx, "Workout", "squats", "")
	twoDaysAgo := midnight(time.Now()).AddDate(0, 0, -2).Add(10 * time.Hour).UnixMilli()
	if _, err := db.Exec(`UPDATE notes SET updated_at = ? WHERE id = ?`, twoDaysAgo, old.ID); err != nil {
		t.Fatal(err)
	}

	res, err := listNotes(d).Run(ctx, json.RawMessage(`{"edited":"2 days ago"}`))
	if err != nil || !strings.Contains(res.Output, "Groceries") || strings.Contains(res.Output, "Workout") {
		t.Fatalf("%v %s", err, res.Output)
	}
	// The same through search, with words and a time.
	res, _ = searchNotes(d).Run(ctx, json.RawMessage(`{"query":"what did I write 2 days ago"}`))
	if !strings.Contains(res.Output, "Groceries") || strings.Contains(res.Output, "Workout") {
		t.Fatalf("search: %s", res.Output)
	}
	res, _ = searchNotes(d).Run(ctx, json.RawMessage(`{"query":"lemons today"}`))
	if !strings.Contains(res.Output, "None of the notes matching \"lemons\" were edited today") || !strings.Contains(res.Output, "Groceries") {
		t.Fatalf("search miss in time: %s", res.Output)
	}
}

func TestTaskLookupSuggestsClosest(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := context.Background()
	ts.Add(ctx, "Email the landlord about the heater", nil, "", tasks.SourceManual)
	ts.Add(ctx, "Buy bread", nil, "", tasks.SourceManual)
	ts.Add(ctx, "Email the plumber", nil, "", tasks.SourceManual)
	// Two tasks share the same words: no guessing, the error lists both.
	_, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"I emailed them","done":true}`))
	if err == nil || !strings.Contains(err.Error(), "Email the landlord about the heater") || !strings.Contains(err.Error(), "plumber") || strings.Contains(err.Error(), "bread") {
		t.Fatalf("%v", err)
	}
	// One task clearly matches (two words, the other only one): it's used,
	// and the reply says how it was picked.
	res, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"I emailed the landlord","done":true}`))
	if err != nil || !strings.Contains(res.Output, "best matches") || !strings.Contains(res.Output, "heater") {
		t.Fatalf("%v %s", err, res.Output)
	}
	// Never for deleting.
	if _, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"buying bread","delete":true}`)); err == nil {
		t.Fatal("deleted on a guess")
	}
	res, _ = listTasks(d).Run(ctx, json.RawMessage(`{"text":"I emailed the landlord"}`))
	if !strings.Contains(res.Output, "share words") || !strings.Contains(res.Output, "heater") {
		t.Fatalf("%s", res.Output)
	}
}

func TestNothingOverdueSaysSo(t *testing.T) {
	all := []tasks.Task{task("Pay the bill", d(2026, 11, 15), false, false)}
	overdue, _ := parseSpan("overdue", spanNow, future)
	out := taskReport(all, overdue, "", false, 30, spanNow)
	if !strings.Contains(out, "No overdue tasks.") || !strings.Contains(out, "next one due is \"Pay the bill\", due Sun 15 Nov (tomorrow)") {
		t.Fatal(out)
	}
}

// The task list refreshes on these: the assistant's changes, and their
// undo, must announce themselves like any other.
func TestTaskChangesAndUndoAreAnnounced(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := context.Background()
	var changes int
	ts.OnChange(func(string) { changes++ })

	res, err := addTask(d).Run(ctx, json.RawMessage(`{"text":"call the bank"}`))
	if err != nil || changes != 1 {
		t.Fatalf("add: %v, %d changes", err, changes)
	}
	if err := res.Undo(ctx); err != nil || changes != 2 {
		t.Fatalf("undo add: %v, %d changes", err, changes)
	}
	milk, _ := ts.Add(ctx, "Buy milk", nil, "", tasks.SourceManual)
	changes = 0
	for _, js := range []string{`{"done":true}`, `{"text":"Buy oat milk"}`, `{"delete":true}`} {
		res, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"`+milk.ID+`",`+js[1:]))
		if err != nil {
			t.Fatal(js, err)
		}
		before := changes
		if err := res.Undo(ctx); err != nil || changes == before {
			t.Fatalf("%s: undo not announced (%v)", js, err)
		}
	}
	if changes != 6 {
		t.Fatalf("%d changes, want 6 (3 changes, 3 undos)", changes)
	}
}

// Empty answers still point at what exists: all tasks when words match
// nothing, and the finished ones when only those are left.
func TestTaskReportEmptyAnswersPointSomewhere(t *testing.T) {
	all := []tasks.Task{task("Email the landlord", time.Time{}, false, false), task("Buy bread", time.Time{}, false, false)}
	if out := taskReport(all, Span{}, "check that off", false, 30, spanNow); !strings.Contains(out, "All the user's tasks") || !strings.Contains(out, "landlord") || !strings.Contains(out, "bread") {
		t.Fatal(out)
	}
	finished := []tasks.Task{task("Buy milk", time.Time{}, false, true)}
	if out := taskReport(finished, Span{}, "", false, 30, spanNow); !strings.Contains(out, "Finished tasks (normally hidden):\n- \"Buy milk\"") || !strings.Contains(out, "id=Buy milk") {
		t.Fatal(out)
	}
}

// {"text": ..., "done": true} with no id names the task; it doesn't reword it.
func TestUpdateTaskTextWithoutID(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := context.Background()
	ts.Add(ctx, "Buy bread", nil, "", tasks.SourceManual)
	ll, _ := ts.Add(ctx, "Email the landlord about the heater", nil, "", tasks.SourceManual)
	if _, err := updateTask(d).Run(ctx, json.RawMessage(`{"text":"I emailed the landlord","done":true}`)); err != nil {
		t.Fatal(err)
	}
	got, _ := findTask(ctx, d, ll.ID)
	if !got.Done || got.Text != "Email the landlord about the heater" {
		t.Fatalf("%+v", got)
	}
}

// A reference that matches nothing ("unmark") falls back to the user's own
// words, when one task plainly matches them.
func TestUpdateTaskFallsBackToTheUsersWords(t *testing.T) {
	d, _, ts := fullDeps(t)
	ctx := withUserPrompt(context.Background(), "actually I didn't buy the milk yet, unmark it")
	ts.Add(ctx, "Buy bread rolls", nil, "", tasks.SourceManual)
	milk, _ := ts.Add(ctx, "Buy milk", nil, "", tasks.SourceManual)
	ts.SetDone(ctx, milk.ID, true)
	res, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"unmark","done":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := findTask(ctx, d, milk.ID); got.Done {
		t.Fatalf("not reopened: %s", res.Output)
	}
	if !strings.Contains(res.Output, "best matches") {
		t.Errorf("reply doesn't say it picked by the user's words: %s", res.Output)
	}
	// Never for deleting.
	if _, err := updateTask(d).Run(ctx, json.RawMessage(`{"id":"zap","delete":true}`)); err == nil {
		t.Fatal("deleted on a guess")
	}
}
