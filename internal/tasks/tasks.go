// Package tasks stores tasks and keeps extracted ones in sync with notes.
package tasks

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

type Task struct {
	ID        string `json:"id"`
	NoteID    string `json:"noteId"`
	NoteTitle string `json:"noteTitle"`
	Text      string `json:"text"`
	DueAt     *int64 `json:"dueAt"`
	HasTime   bool   `json:"hasTime"`
	Done      bool   `json:"done"`
	Source    string `json:"source"`
}

const (
	SourceExtracted = "extracted"
	SourceAgent     = "agent"
	SourceManual    = "manual"
	// SourceSuggested tasks come from smarter (model-assisted) extraction.
	// They're marked in the UI and can be dismissed; a dismissed one keeps
	// its row (as SourceDismissed) so it's never suggested again.
	SourceSuggested = "suggested"
	SourceDismissed = "dismissed"
)

type Service struct {
	db       *sql.DB
	dayFirst atomic.Bool
	now      func() time.Time
	onChange func(id string)
}

// OnChange registers fn to run after every change to tasks, whoever made
// it (the task list, the assistant, an undo, a note's checkboxes), with
// the task's id, or the note's for a note's tasks. Set it once, at startup.
func (s *Service) OnChange(fn func(id string)) { s.onChange = fn }

func (s *Service) changed(id string) {
	if s.onChange != nil {
		s.onChange(id)
	}
}

func NewService(db *sql.DB, dayFirst bool) *Service {
	s := &Service{db: db, now: time.Now}
	s.dayFirst.Store(dayFirst)
	return s
}

// SetDayFirst changes how numeric dates like 03/04 are read.
func (s *Service) SetDayFirst(on bool) { s.dayFirst.Store(on) }

func (s *Service) extractor() Extractor {
	return Extractor{Dates: DateParser{DayFirst: s.dayFirst.Load()}}
}

// SyncNote reconciles a note's extracted tasks with its current text.
// Tasks the user completed stay completed; tasks whose line vanished go.
func (s *Service) SyncNote(ctx context.Context, noteID, plain string) error {
	now := s.now()
	found := s.extractor().Extract(plain, now)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	existing := map[string]bool{} // fingerprint → done
	rows, err := tx.QueryContext(ctx, `SELECT fingerprint, done FROM tasks WHERE note_id = ? AND source = ?`, noteID, SourceExtracted)
	if err != nil {
		return err
	}
	for rows.Next() {
		var fp string
		var done bool
		if err := rows.Scan(&fp, &done); err != nil {
			rows.Close()
			return err
		}
		existing[fp] = done
	}
	rows.Close()

	ms := now.UnixMilli()
	keep := make([]any, 0, len(found)+2)
	keep = append(keep, noteID, SourceExtracted)
	for _, c := range found {
		var due any
		hasTime := false
		if c.Due != nil {
			due, hasTime = c.Due.At.UnixMilli(), c.Due.HasTime
		}
		// A checkbox says whether it's done; for TODO and "remember to"
		// lines, a task ticked off in the task list stays ticked.
		done := c.Done
		if !c.Checkbox {
			done = done || existing[c.Fingerprint]
		}
		_, err := tx.ExecContext(ctx,
			`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			 ON CONFLICT(note_id, fingerprint) DO UPDATE SET
			   text = excluded.text, due_at = excluded.due_at, has_time = excluded.has_time,
			   done = excluded.done, updated_at = excluded.updated_at`,
			uuid.Must(uuid.NewV7()).String(), noteID, c.Fingerprint, c.Text, due, hasTime, done, SourceExtracted, ms, ms)
		if err != nil {
			return err
		}
		keep = append(keep, c.Fingerprint)
	}

	q := `DELETE FROM tasks WHERE note_id = ? AND source = ?`
	if len(found) > 0 {
		q += ` AND fingerprint NOT IN (?` + strings.Repeat(",?", len(found)-1) + `)`
	}
	if _, err := tx.ExecContext(ctx, q, keep...); err != nil {
		return err
	}
	if _, err := s.dropOrphanedSuggestions(ctx, tx, noteID, plain); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.changed(noteID)
	return nil
}

// List returns tasks; open tasks first, soonest due first.
func (s *Service) List(ctx context.Context, includeDone bool) ([]Task, error) {
	q := `SELECT t.id, COALESCE(t.note_id, ''), COALESCE(n.title, ''), t.text, t.due_at, t.has_time, t.done, t.source
	      FROM tasks t LEFT JOIN notes n ON n.id = t.note_id
	      WHERE (t.note_id IS NULL OR n.deleted_at IS NULL) AND t.source != 'dismissed'`
	if !includeDone {
		q += ` AND t.done = 0`
	}
	q += ` ORDER BY t.done, t.due_at IS NULL, t.due_at, t.created_at DESC LIMIT 500`
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.NoteID, &t.NoteTitle, &t.Text, &t.DueAt, &t.HasTime, &t.Done, &t.Source); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Service) SetDone(ctx context.Context, id string, done bool) error {
	res, err := s.db.ExecContext(ctx, `UPDATE tasks SET done = ?, updated_at = ? WHERE id = ?`, done, s.now().UnixMilli(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("task not found")
	}
	s.changed(id)
	return nil
}

// Origin says where a task came from: its note and fingerprint, and
// whether it was extracted (so it may have a checkbox in that note).
func (s *Service) Origin(ctx context.Context, id string) (noteID, fingerprint string, extracted bool, err error) {
	var note sql.NullString
	var source string
	err = s.db.QueryRowContext(ctx, `SELECT note_id, fingerprint, source FROM tasks WHERE id = ?`, id).Scan(&note, &fingerprint, &source)
	return note.String, fingerprint, source == SourceExtracted, err
}

// MatchesLine reports whether a note line is the one that produced a task.
func (s *Service) MatchesLine(line, fingerprint string) bool {
	return s.extractor().FingerprintOf(line, s.now()) == fingerprint
}

// Explicit reports whether the rule-based extractor already turns this
// line into a task (checkbox, TODO, "remember to…", due + date).
func (s *Service) Explicit(line string) bool {
	return s.extractor().FingerprintOf(line, s.now()) != ""
}

// AddSuggested stores a task proposed by smarter extraction. due is the
// date phrase the model quoted ("next friday"), parsed like any other.
// It never duplicates a task already in that note, and never brings back
// one the user dismissed. line is the note line it came from ("" if
// unknown); the suggestion is removed when that line leaves the note.
// It reports whether a task was added.
func (s *Service) AddSuggested(ctx context.Context, noteID, text, due, line string) (bool, error) {
	text = tidy(text)
	if text == "" {
		return false, nil
	}
	now := s.now()
	var dueAt any
	hasTime := false
	if w, _, found := s.extractor().Dates.Find(due, now); found && strings.TrimSpace(due) != "" {
		dueAt, hasTime = w.At.UnixMilli(), w.HasTime
	}
	var source any
	if strings.TrimSpace(line) != "" {
		source = LineHash(line)
	}
	ms := now.UnixMilli()
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, source_line, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?) ON CONFLICT(note_id, fingerprint) DO NOTHING`,
		uuid.Must(uuid.NewV7()).String(), noteID, fingerprint(text), text, dueAt, hasTime, SourceSuggested, source, ms, ms)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	if n > 0 {
		s.changed(noteID)
	}
	return n > 0, nil
}

// Dismiss hides a suggested task for good.
func (s *Service) Dismiss(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE tasks SET source = ?, updated_at = ? WHERE id = ? AND source = ?`,
		SourceDismissed, s.now().UnixMilli(), id, SourceSuggested)
	if err == nil {
		s.changed(id)
	}
	return err
}

// Add creates a task directly (manual entry or agent action).
func (s *Service) Add(ctx context.Context, text string, due *When, noteID, source string) (Task, error) {
	text = tidy(text)
	if text == "" {
		return Task{}, errors.New("task text is empty")
	}
	if due == nil {
		if w, rest, ok := s.extractor().Dates.Find(text, s.now()); ok {
			due, text = &w, tidy(rest)
		}
	}
	t := Task{ID: uuid.Must(uuid.NewV7()).String(), NoteID: noteID, Text: text, Source: source}
	var dueAt any
	if due != nil {
		ms := due.At.UnixMilli()
		t.DueAt, t.HasTime, dueAt = &ms, due.HasTime, ms
	}
	var note any
	if noteID != "" {
		note = noteID
	}
	now := s.now().UnixMilli()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		t.ID, note, t.ID, t.Text, dueAt, t.HasTime, source, now, now)
	if err == nil {
		s.changed(t.ID)
	}
	return t, err
}

func (s *Service) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, id)
	if err == nil {
		s.changed(id)
	}
	return err
}

// ParseDate reads a due date the way task lines are read: "friday 3pm",
// "next week", "20 nov", "2026-11-20T15:00". ok is false unless the whole
// text is a date (bar words like "by" or "on").
func (s *Service) ParseDate(text string) (When, bool) {
	w, rest, ok := s.extractor().Dates.Find(text, s.now())
	if !ok {
		return When{}, false
	}
	for _, word := range strings.Fields(strings.ToLower(rest)) {
		switch strings.Trim(word, ",.") {
		case "", "at", "by", "on", "due", "the", "before", "until", "of":
		default:
			return When{}, false
		}
	}
	return w, true
}

// Edit changes a task's text and due date. Empty text keeps the text; a nil
// due keeps the date unless clearDue.
func (s *Service) Edit(ctx context.Context, id, text string, due *When, clearDue bool) error {
	q, params := `UPDATE tasks SET updated_at = ?`, []any{s.now().UnixMilli()}
	if text = tidy(text); text != "" {
		q += `, text = ?`
		params = append(params, text)
	}
	switch {
	case due != nil:
		q += `, due_at = ?, has_time = ?`
		params = append(params, due.At.UnixMilli(), due.HasTime)
	case clearDue:
		q += `, due_at = NULL, has_time = 0`
	}
	res, err := s.db.ExecContext(ctx, q+` WHERE id = ?`, append(params, id)...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("task not found")
	}
	s.changed(id)
	return nil
}

// Reinsert puts back a task deleted with Delete (undo). Only tasks that
// weren't extracted from a note can be deleted, and their fingerprint is
// their id.
func (s *Service) Reinsert(ctx context.Context, t Task) error {
	var note, due any
	if t.NoteID != "" {
		note = t.NoteID
	}
	if t.DueAt != nil {
		due = *t.DueAt
	}
	now := s.now().UnixMilli()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO tasks (id, note_id, fingerprint, text, due_at, has_time, done, source, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, note, t.ID, t.Text, due, t.HasTime, t.Done, t.Source, now, now)
	if err == nil {
		s.changed(t.ID)
	}
	return err
}
