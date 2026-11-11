package evals

import (
	"context"
	"strings"
	"testing"

	"thynote/internal/notes"
	"thynote/internal/tasks"
)

// Ticking a task ticks its checkbox in the note; unticking the checkbox in
// the note reopens the task. The two never disagree.
func TestTaskAndCheckboxStayInSync(t *testing.T) {
	db, cleanup, err := tempDB()
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	ctx := context.Background()
	ns, ts := notes.NewService(db), tasks.NewService(db, true)
	n, _ := ns.CreateFromText(ctx, "Lab", "[ ] write up the lab report by friday\n[ ] buy milk", "")
	sync := func() {
		_, plain, _ := ns.Plain(ctx, n.ID)
		if err := ts.SyncNote(ctx, n.ID, plain); err != nil {
			t.Fatal(err)
		}
	}
	sync()
	list, _ := ts.List(ctx, true)
	var report tasks.Task
	for _, x := range list {
		if strings.HasPrefix(x.Text, "Write up") {
			report = x
		}
	}
	if report.ID == "" {
		t.Fatalf("task not extracted: %+v", list)
	}

	// Tick in the task list → checkbox in the note (the app does this in TasksAPI.SetDone).
	ts.SetDone(ctx, report.ID, true)
	noteID, fp, _, _ := ts.Origin(ctx, report.ID)
	if ok, err := ns.SetChecked(ctx, noteID, func(l string) bool { return ts.MatchesLine(l, fp) }, true); !ok || err != nil {
		t.Fatalf("checkbox not updated: %v %v", ok, err)
	}
	_, plain, _ := ns.Plain(ctx, n.ID)
	if !strings.Contains(plain, "[x] write up the lab report by friday") || !strings.Contains(plain, "[ ] buy milk") {
		t.Fatalf("note:\n%s", plain)
	}
	sync()
	if l, _ := ts.List(ctx, true); !doneOf(l, report.ID) {
		t.Fatal("task reopened after the note saved")
	}

	// Untick in the note → task reopens.
	ns.SetChecked(ctx, n.ID, func(l string) bool { return ts.MatchesLine(l, fp) }, false)
	sync()
	if l, _ := ts.List(ctx, true); doneOf(l, report.ID) {
		t.Fatal("unticking the checkbox should reopen the task")
	}
}

func doneOf(list []tasks.Task, id string) bool {
	for _, x := range list {
		if x.ID == id {
			return x.Done
		}
	}
	return false
}
