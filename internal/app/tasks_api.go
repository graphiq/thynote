package app

import (
	"thynote/internal/tasks"
)

type TasksAPI struct{ a *App }

func (t *TasksAPI) List(includeDone bool) ([]tasks.Task, error) {
	return t.a.tasks.List(t.a.ctx, includeDone)
}

// SetDone ticks a task and, if it came from a checkbox, that checkbox in
// its note too, so the note and the task list never disagree.
func (t *TasksAPI) SetDone(id string, done bool) error {
	a := t.a
	if err := a.tasks.SetDone(a.ctx, id, done); err != nil {
		return err
	}
	noteID, fp, extracted, err := a.tasks.Origin(a.ctx, id)
	if err != nil || noteID == "" || !extracted {
		return nil // manual tasks and agent tasks have no checkbox
	}
	_, err = a.notes.SetChecked(a.ctx, noteID, func(line string) bool { return a.tasks.MatchesLine(line, fp) }, done)
	return err
}

// Add parses natural dates in the text: "call lab tomorrow 3pm".
func (t *TasksAPI) Add(text string) (tasks.Task, error) {
	return t.a.tasks.Add(t.a.ctx, text, nil, "", tasks.SourceManual)
}

func (t *TasksAPI) Delete(id string) error { return t.a.tasks.Delete(t.a.ctx, id) }

// Dismiss hides a task suggested by smarter extraction, for good.
func (t *TasksAPI) Dismiss(id string) error {
	err := t.a.tasks.Dismiss(t.a.ctx, id)
	if err == nil {
		t.a.emit("tasks:changed", id)
	}
	return err
}

// SmartStatus reports what smarter extraction did this session.
func (t *TasksAPI) SmartStatus() SmartStatus { return t.a.smart.snapshot() }
