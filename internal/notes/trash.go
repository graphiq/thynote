package notes

import (
	"context"
	"time"
)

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
