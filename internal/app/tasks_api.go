package app

import (
	"errors"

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

// Delete removes a task you added (or a suggestion). A task found in a
// note belongs to its line, and the next save would bring it back, so
// those are refused: edit the note instead.
func (t *TasksAPI) Delete(id string) error {
	if _, _, extracted, err := t.a.tasks.Origin(t.a.ctx, id); err != nil {
		return err
	} else if extracted {
		return errors.New("this task comes from a line in a note: remove the line to delete it")
	}
	return t.a.tasks.Delete(t.a.ctx, id)
}

// Reinsert puts back a task removed with Delete (the toast's Undo).
func (t *TasksAPI) Reinsert(task tasks.Task) error { return t.a.tasks.Reinsert(t.a.ctx, task) }

// Dismiss hides a task suggested by smarter extraction, for good.
func (t *TasksAPI) Dismiss(id string) error {
	return t.a.tasks.Dismiss(t.a.ctx, id) // the list refreshes on "tasks:changed" (tasks.OnChange)
}

// SmartStatus reports what smarter extraction did this session.
func (t *TasksAPI) SmartStatus() SmartStatus { return t.a.smart.snapshot() }
