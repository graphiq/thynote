package tasks

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"strings"
)

// querier is a *sql.DB or a *sql.Tx.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// LineHash identifies a line of a note regardless of spacing and case.
// Smarter extraction uses it to remember which lines a model has read
// (task_scans) and which line each suggestion came from (tasks.source_line).
func LineHash(line string) string {
	sum := sha1.Sum([]byte(strings.ToLower(strings.Join(strings.Fields(line), " "))))
	return hex.EncodeToString(sum[:8])
}

// dropOrphanedSuggestions removes open suggestions whose source line is no
// longer in the note: the note is the source of truth, for suggestions as
// for the rules' tasks. Ticked ones stay (they're history), dismissed ones
// stay (so they're never suggested again), and suggestions from before
// lines were recorded (source_line NULL) are left alone.
func (s *Service) dropOrphanedSuggestions(ctx context.Context, q querier, noteID, plain string) (bool, error) {
	present := map[string]bool{}
	for _, raw := range strings.Split(plain, "\n") {
		if line := strings.TrimSpace(raw); line != "" {
			present[LineHash(line)] = true
		}
	}
	rows, err := q.QueryContext(ctx,
		`SELECT id, source_line FROM tasks WHERE note_id = ? AND source = ? AND done = 0 AND source_line IS NOT NULL`,
		noteID, SourceSuggested)
	if err != nil {
		return false, err
	}
	var gone []string
	for rows.Next() {
		var id, line string
		if err := rows.Scan(&id, &line); err != nil {
			rows.Close()
			return false, err
		}
		if !present[line] {
			gone = append(gone, id)
		}
	}
	rows.Close()
	for _, id := range gone {
		if _, err := q.ExecContext(ctx, `DELETE FROM tasks WHERE id = ?`, id); err != nil {
			return false, err
		}
	}
	return len(gone) > 0, nil
}
