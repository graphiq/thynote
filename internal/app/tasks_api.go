package app

import (
	"thynote/internal/tasks"
)

type TasksAPI struct{ a *App }

func (t *TasksAPI) List(includeDone bool) ([]tasks.Task, error) {
	return t.a.tasks.List(t.a.ctx, includeDone)
}

func (t *TasksAPI) SetDone(id string, done bool) error {
	return t.a.tasks.SetDone(t.a.ctx, id, done)
}

// Add parses natural dates in the text: "call lab tomorrow 3pm".
func (t *TasksAPI) Add(text string) (tasks.Task, error) {
	return t.a.tasks.Add(t.a.ctx, text, nil, "", tasks.SourceManual)
}

func (t *TasksAPI) Delete(id string) error { return t.a.tasks.Delete(t.a.ctx, id) }
