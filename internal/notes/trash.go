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

// EachBody streams every note body, deleted ones included (they can still
// be restored, so whatever they reference must be kept).
func (s *Service) EachBody(ctx context.Context, fn func(body string)) error {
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
	ID        string
	Title     string
	Folder    string
	DeletedAt int64
}

// Trash lists deleted notes, most recently deleted first.
func (s *Service) Trash(ctx context.Context, limit int) ([]Trashed, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT n.id, n.title, COALESCE(f.name, ''), n.deleted_at FROM notes n
		 LEFT JOIN folders f ON f.id = n.folder_id
		 WHERE n.deleted_at IS NOT NULL ORDER BY n.deleted_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Trashed
	for rows.Next() {
		var t Trashed
		if err := rows.Scan(&t.ID, &t.Title, &t.Folder, &t.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
