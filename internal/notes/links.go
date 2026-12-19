package notes

import (
	"context"
	"encoding/json"
	"strings"
)

// RelabelMentions sets the title a body remembers for the notes it mentions
// with this id, and reports whether anything changed. (The editor shows the
// current title; the remembered one is for search and for deleted notes.)
func RelabelMentions(body, id, label string) (string, bool) {
	if !strings.Contains(body, id) {
		return body, false
	}
	var doc any
	d := json.NewDecoder(strings.NewReader(body))
	d.UseNumber()
	if d.Decode(&doc) != nil {
		return body, false
	}
	changed := false
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if attrs, ok := v["attrs"].(map[string]any); ok && v["type"] == "mention" && attrs["id"] == id && attrs["label"] != label {
				attrs["label"] = label
				changed = true
			}
			for _, c := range v {
				walk(c)
			}
		case []any:
			for _, c := range v {
				walk(c)
			}
		}
	}
	walk(doc)
	if !changed {
		return body, false
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return body, false
	}
	return string(out), true
}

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
