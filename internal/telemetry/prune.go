package telemetry

import (
	"context"
	"database/sql"
	"time"
)

// Prune drops metric points recorded before the cutoff.
func Prune(ctx context.Context, db *sql.DB, before time.Time) (int64, error) {
	res, err := db.ExecContext(ctx, `DELETE FROM metrics WHERE at < ?`, before.UnixMilli())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
