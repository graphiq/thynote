package notes

import (
	"context"
	"time"
)

// TrashDays is how long a deleted note stays restorable; housekeeping then
// removes it for good (app/cleanup.go).
const TrashDays = 30

// PurgeDeleted permanently removes notes deleted before the cutoff. Their
// search chunks and tasks go with them (ON DELETE CASCADE), and the FTS
// index follows through its trigger.
func (s *Service) PurgeDeleted(ctx context.Context, before time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE deleted_at IS NOT NULL AND deleted_at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// EachBody streams every note body, deleted ones and kept versions included
// (they can still be restored, so whatever they reference must be kept).
func (s *Service) EachBody(ctx context.Context, fn func(body string)) error {
	if err := s.eachNoteBody(ctx, fn); err != nil {
		return err
	}
	return s.eachVersionBody(ctx, fn)
}

func (s *Service) eachNoteBody(ctx context.Context, fn func(body string)) error {
	rows, err := s.db.QueryContext(ctx, `SELECT body FROM notes`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return err
		}
		fn(body)
	}
	return rows.Err()
}

// Trashed is a note in the trash.
type Trashed struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Folder    string `json:"folder"`
	DeletedAt int64  `json:"deletedAt"`
}

// Trash lists deleted notes, most recently deleted first.
func (s *Service) Trash(ctx context.Context, limit int) ([]Trashed, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT n.id, n.title, COALESCE(f.name, ''), n.deleted_at, `+isLocked+` FROM notes n
		 LEFT JOIN folders f ON f.id = n.folder_id
		 WHERE n.deleted_at IS NOT NULL ORDER BY n.deleted_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Trashed
	for rows.Next() {
		var t Trashed
		var locked bool
		if err := rows.Scan(&t.ID, &t.Title, &t.Folder, &t.DeletedAt, &locked); err != nil {
			return nil, err
		}
		if locked {
			t.Title = LockedTitle
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTrashed reads a note that is in the trash, so it can be looked at
// before it's restored. Notes that aren't deleted aren't returned.
func (s *Service) GetTrashed(ctx context.Context, id string) (Note, error) {
	return scanNote(s.db.QueryRowContext(ctx, `SELECT `+noteCols+noteFrom+`WHERE n.id = ? AND n.deleted_at IS NOT NULL`, id))
}

// DeleteForever removes one note from the trash for good. Only notes that
// are already deleted can go this way.
func (s *Service) DeleteForever(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ? AND deleted_at IS NOT NULL`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.emit(Change{NoteID: id, Deleted: true})
	return nil
}

// EmptyTrash removes every deleted note for good and reports how many.
func (s *Service) EmptyTrash(ctx context.Context) (int, error) {
	trash, err := s.Trash(ctx, 1_000_000)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, t := range trash {
		if err := s.DeleteForever(ctx, t.ID); err != nil && err != ErrNotFound {
			return n, err
		}
		n++
	}
	return n, nil
}
