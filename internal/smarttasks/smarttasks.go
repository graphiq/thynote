// Package smarttasks finds tasks the rule-based extractor misses ("should
// probably email the lab at some point") by asking a model. It is opt-in
// and built to spend as little as possible:
//
//   - only lines it has never read are sent (hashes kept in task_scans),
//   - lines the rules already turn into tasks are skipped,
//   - one small request per scan, capped in size,
//   - results are suggestions the user can dismiss; notes are never edited.
package smarttasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thynote/internal/llm"
	"thynote/internal/tasks"
)

const (
	minLine  = 12   // characters; shorter lines rarely hold a task
	maxLines = 40   // per request
	maxChars = 6000 // per request
)

// Scanner remembers what it has read and turns model answers into
// suggested tasks.
type Scanner struct {
	db    *sql.DB
	tasks *tasks.Service
	now   func() time.Time
}

func New(db *sql.DB, ts *tasks.Service) *Scanner {
	return &Scanner{db: db, tasks: ts, now: time.Now}
}

// Result says what one scan did, for status and usage reporting.
type Result struct {
	Sent  int // lines sent to the model (0 means no request was made)
	Added int
	Usage llm.Usage
}

// Scan reads the note's new lines with the model and stores any tasks it
// finds as suggestions.
func (s *Scanner) Scan(ctx context.Context, p llm.Provider, model, noteID, plain string) (Result, error) {
	var res Result
	lines, hashes, err := s.unread(ctx, noteID, plain)
	if err != nil || len(lines) == 0 {
		return res, err
	}
	res.Sent = len(lines)

	resp, err := p.Chat(ctx, llm.Request{
		Model:       model,
		Temperature: 0,
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: instructions},
			{Role: llm.RoleUser, Content: prompt(s.now(), lines)},
		},
	})
	if err != nil {
		return res, err
	}
	res.Usage = resp.Usage
	found, err := parse(resp.Message.Content)
	if err != nil {
		return res, err // lines stay unread, so the next pause tries again
	}
	for _, t := range found {
		added, err := s.tasks.AddSuggested(ctx, noteID, t.Text, t.Due, sourceLine(t, lines))
		if err != nil {
			return res, err
		}
		if added {
			res.Added++
		}
	}
	return res, s.markRead(ctx, noteID, hashes)
}

// unread returns the note's lines worth sending: not read before, not
// already a task by the rules, long enough to matter.
func (s *Scanner) unread(ctx context.Context, noteID, plain string) ([]string, []string, error) {
	seen := map[string]bool{}
	rows, err := s.db.QueryContext(ctx, `SELECT line_hash FROM task_scans WHERE note_id = ?`, noteID)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			rows.Close()
			return nil, nil, err
		}
		seen[h] = true
	}
	rows.Close()

	var lines, hashes []string
	chars := 0
	for _, raw := range strings.Split(plain, "\n") {
		line := strings.TrimSpace(raw)
		h := tasks.LineHash(line)
		if len(line) < minLine || seen[h] || strings.HasPrefix(line, "[ ] ") || strings.HasPrefix(line, "[x] ") || s.tasks.Explicit(line) {
			continue
		}
		if len(lines) == maxLines || chars+len(line) > maxChars {
			break // the rest waits for the next scan
		}
		seen[h] = true // duplicate lines count once
		lines = append(lines, line)
		hashes = append(hashes, h)
		chars += len(line)
	}
	return lines, hashes, nil
}

func (s *Scanner) markRead(ctx context.Context, noteID string, hashes []string) error {
	for _, h := range hashes {
		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO task_scans (note_id, line_hash) VALUES (?, ?)`, noteID, h); err != nil {
			return err
		}
	}
	return nil
}

// sourceLine is the line a found task came from: the one the model named,
// else the sent line sharing the most words with the task, else "" (then
// the suggestion is never removed automatically: a safe default).
func sourceLine(t found, lines []string) string {
	if t.Line >= 1 && t.Line <= len(lines) {
		return lines[t.Line-1]
	}
	best, bestN := "", 0
	words := strings.Fields(strings.ToLower(t.Text))
	for _, l := range lines {
		ll, n := strings.ToLower(l), 0
		for _, w := range words {
			if len(w) > 3 && strings.Contains(ll, w) {
				n++
			}
		}
		if n > bestN {
			best, bestN = l, n
		}
	}
	return best
}

const instructions = `You find tasks in lines from someone's notes.
A task is something the writer intends or needs to do ("should email the lab", "the essay is due next week").
Not facts, not things already done, not other people's jobs.
Answer with JSON only: {"tasks":[{"line":1,"text":"…","due":"…"}]}
- "line": the number of the line the task comes from.
- "text": short and imperative, e.g. "Email the lab about the RA position".
- "due": the date or time words exactly as written ("next friday", "end of month"), or "" if none.
If there are no tasks, answer {"tasks":[]}.`

func prompt(now time.Time, lines []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Today is %s.\nLines:\n", now.Format("Monday 2 January 2006"))
	for i, l := range lines {
		fmt.Fprintf(&b, "%d. %s\n", i+1, l)
	}
	return b.String()
}

type found struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	Due  string `json:"due"`
}

// parse reads the model's JSON, tolerating code fences or chatter around it.
func parse(reply string) ([]found, error) {
	start, end := strings.Index(reply, "{"), strings.LastIndex(reply, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("no JSON in reply")
	}
	var out struct {
		Tasks []found `json:"tasks"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &out); err != nil {
		return nil, err
	}
	return out.Tasks, nil
}
