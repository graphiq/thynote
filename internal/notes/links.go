package notes

import (
	"context"
	"strings"
)

// Link is a note that mentions another.
type Link struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Backlinks lists the live notes that @mention id, most recently edited
// first. A mention is stored in the note's body as a mention node carrying
// the target's id, so the body is matched for that id; ids are UUIDs, so a
// match is never a coincidence.
func (s *Service) Backlinks(ctx context.Context, id string) ([]Link, error) {
	if strings.TrimSpace(id) == "" {
		return nil, nil
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, title FROM notes
		 WHERE deleted_at IS NULL AND id != ? AND instr(body, '"mention"') > 0 AND instr(body, ?) > 0
		 ORDER BY updated_at DESC LIMIT 50`,
		id, `"id":"`+id+`"`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Link
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.ID, &l.Title); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
