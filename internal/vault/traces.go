package vault

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"thynote/internal/notes"
)

// eraseTraces removes what other parts of the app remember of a note's text:
// the assistant's log, its title inside notes that mention it, and sync's
// fingerprints of it. It returns the notes it relabelled.
func eraseTraces(ctx context.Context, tx *sql.Tx, id string, p plainNote) ([]string, error) {
	if err := eraseRuns(ctx, tx, id, p); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, clearSyncOf(`SELECT ?1`), id); err != nil {
		return nil, err
	}
	return relabel(ctx, tx, id)
}

// clearSyncOf empties what sync keeps about locked notes, for the note ids a
// query gives. A hash of a short text could be found by guessing. The records
// themselves stay: their edit counts are still right, and say nothing.
func clearSyncOf(ids string) string {
	return fmt.Sprintf(`UPDATE sync_records SET hash = '', lost = '', seen = 0, pending = NULL
		WHERE deleted = 0 AND EXISTS (WITH ids(id) AS (%s) SELECT 1 FROM ids
			WHERE key IN ('note:' || id, 'meta:' || id)
			   OR substr(key, 1, length(id) + 8) = 'task:n:' || id || ':'
			   OR substr(key, 1, length(id) + 6) = 'done:' || id || ':')`, ids)
}

// relabel replaces the title that other notes remember for this one.
func relabel(ctx context.Context, tx *sql.Tx, id string) ([]string, error) {
	type change struct{ id, body string }
	read := func(query string, unpack bool, args ...any) ([]change, error) {
		rows, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []change
		for rows.Next() {
			var key string
			var raw []byte
			if err := rows.Scan(&key, &raw); err != nil {
				return nil, err
			}
			body := string(raw)
			if unpack {
				if body, err = notes.UnpackBody(raw); err != nil {
					return nil, err
				}
			}
			if body, ok := notes.RelabelMentions(body, id, notes.LockedTitle); ok {
				out = append(out, change{key, body})
			}
		}
		return out, rows.Err()
	}
	live, err := read(`SELECT id, body FROM notes WHERE instr(body, ?) > 0`, false, id)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, c := range live {
		// One later than it was, so sync passes it on; its place in lists stays.
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET body = ?, plain = ?, updated_at = updated_at + 1 WHERE id = ?`,
			c.body, notes.PlainText(c.body), c.id); err != nil {
			return nil, err
		}
		ids = append(ids, c.id)
	}
	kept, err := read(`SELECT id, body FROM note_versions`, true)
	if err != nil {
		return nil, err
	}
	for _, c := range kept {
		packed, err := notes.PackBody(c.body)
		if err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE note_versions SET body = ? WHERE id = ?`, packed, c.id); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// eraseRuns deletes the assistant's log of every request that touched the
// note: one naming its id, or quoting it. Rather a run too many than a
// sentence of the note left behind.
func eraseRuns(ctx context.Context, tx *sql.Tx, id string, p plainNote) error {
	q := quotesOf(id, p)
	rows, err := tx.QueryContext(ctx,
		`SELECT id, prompt || ' ' || outcome FROM agent_runs UNION ALL SELECT run_id, data FROM agent_events`)
	if err != nil {
		return err
	}
	defer rows.Close()
	touched := map[string]bool{}
	for rows.Next() {
		var run, text string
		if err := rows.Scan(&run, &text); err != nil {
			return err
		}
		if !touched[run] && q.in(text) {
			touched[run] = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	for run := range touched {
		if _, err := tx.ExecContext(ctx, `DELETE FROM agent_runs WHERE id = ?`, run); err != nil {
			return err
		}
	}
	return nil
}

// quotes recognises a note in other text, however that was escaped or cut.
type quotes struct {
	id    string
	runs  map[string]bool // every few words in a row of the note
	short []string        // its titles and lines too short for that
}

const quoteWords = 5

func quotesOf(id string, p plainNote) quotes {
	q := quotes{id: id, runs: map[string]bool{}}
	add := func(text string) {
		w := words(text)
		if len(w) >= quoteWords {
			eachRun(w, func(s string) bool { q.runs[s] = true; return true })
		} else if s := strings.Join(w, " "); len(w) > 1 || len(s) >= 8 {
			q.short = append(q.short, " "+s+" ")
		}
	}
	add(p.Title)
	for _, ver := range p.versions {
		add(ver.Title)
	}
	for _, body := range p.bodies() {
		plain := notes.PlainText(body)
		add(plain)
		for _, line := range strings.Split(plain, "\n") {
			if w := words(line); len(w) > 1 && len(w) < quoteWords && len(line) >= 12 {
				add(line)
			}
		}
	}
	return q
}

func (q quotes) in(text string) bool {
	if strings.Contains(text, q.id) {
		return true
	}
	w := words(text)
	found := false
	eachRun(w, func(s string) bool { found = q.runs[s]; return !found })
	if found || len(q.short) == 0 {
		return found
	}
	joined := " " + strings.Join(w, " ") + " "
	for _, s := range q.short {
		if strings.Contains(joined, s) {
			return true
		}
	}
	return false
}

func eachRun(w []string, fn func(string) bool) {
	for i := 0; i+quoteWords <= len(w); i++ {
		if !fn(strings.Join(w[i:i+quoteWords], " ")) {
			return
		}
	}
}

// escapes are JSON's, possibly escaped again: a tool's result is JSON inside
// the log's JSON.
var escapes = regexp.MustCompile(`\\+(u[0-9a-fA-F]{4}|["/bfnrt])`)

func words(s string) []string {
	s = escapes.ReplaceAllString(s, " ")
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
