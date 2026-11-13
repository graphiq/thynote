package agent

import (
	"context"
	"fmt"
	"strings"

	"thynote/internal/notes"
	"thynote/internal/tasks"
)

// findNote resolves what a model passed as a note "id". Models often pass
// the title instead ("Untitled thoughts"); refusing that made smaller models
// give up with "note not found". A title counts when exactly one note has it.
// The errors say what to do next, so the model can recover.
func findNote(ctx context.Context, d Deps, ref string) (notes.Note, error) {
	ref = strings.TrimSpace(ref)
	if n, err := d.Notes.Get(ctx, ref); err == nil {
		return n, nil
	}
	title := strings.Trim(ref, `"'“”‘’ `)
	all, err := d.Notes.Scan(ctx, 0, 5000)
	if err != nil {
		return notes.Note{}, err
	}
	var ids []string
	for _, n := range all {
		if strings.EqualFold(strings.TrimSpace(n.Title), title) {
			ids = append(ids, n.ID)
		}
	}
	switch len(ids) {
	case 1:
		return d.Notes.Get(ctx, ids[0])
	case 0:
		return notes.Note{}, fmt.Errorf("no note has the id or title %q; call search_notes to find it, then pass its id", ref)
	}
	return notes.Note{}, fmt.Errorf("%d notes are titled %q; call search_notes and pass the id of the one you mean", len(ids), title)
}

// findTask does the same for tasks: an id, or words from exactly one open task.
func findTask(ctx context.Context, d Deps, ref string) (tasks.Task, error) {
	ref = strings.TrimSpace(ref)
	list, err := d.Tasks.List(ctx, true)
	if err != nil {
		return tasks.Task{}, err
	}
	var matches []tasks.Task
	for _, t := range list {
		if t.ID == ref {
			return t, nil
		}
		if !t.Done && ref != "" && strings.Contains(strings.ToLower(t.Text), strings.ToLower(strings.Trim(ref, `"'“”`))) {
			matches = append(matches, t)
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return tasks.Task{}, fmt.Errorf("no open task has the id or text %q; call list_tasks to get its id", ref)
	}
	return tasks.Task{}, fmt.Errorf("%d open tasks match %q; call list_tasks and pass the id of the one you mean", len(matches), ref)
}

// passage returns about n characters of text around where the query's words
// appear most densely, trimmed to word boundaries. "" if no word matches.
func passage(text, query string, n int) string {
	lower := []rune(strings.ToLower(text))
	runes := []rune(text)
	var words [][]rune
	for _, w := range strings.Fields(strings.ToLower(query)) {
		// Skip short words ("is", "at"), except in scripts where words are short (中文 "牙医").
		if w = strings.Trim(w, `.,;:!?"'“”()`); len([]rune(w)) > 2 || (len([]rune(w)) == 2 && []rune(w)[0] > 0x2E80) {
			words = append(words, []rune(w))
		}
	}
	// Positions of every query word.
	var hits []int
	for _, w := range words {
		for i := 0; i+len(w) <= len(lower); i++ {
			if string(lower[i:i+len(w)]) == string(w) {
				hits = append(hits, i)
			}
		}
	}
	if len(hits) == 0 {
		return ""
	}
	if len(runes) <= n {
		return strings.Join(strings.Fields(text), " ")
	}
	// The window (starting a little before a hit) that holds the most hits.
	best, bestCount := 0, -1
	for _, h := range hits {
		start := max(0, h-n/4)
		count := 0
		for _, o := range hits {
			if o >= start && o < start+n {
				count++
			}
		}
		if count > bestCount {
			best, bestCount = start, count
		}
	}
	end := min(len(runes), best+n)
	// Snap to word boundaries, but not far: text without spaces (Chinese,
	// Japanese, a long URL) would otherwise run past the window.
	for k := 0; k < 12 && best > 0 && best < end && runes[best-1] != ' ' && runes[best-1] != '\n'; k++ {
		best++
	}
	for k := 0; k < 12 && end < len(runes) && runes[end] != ' ' && runes[end] != '\n'; k++ {
		end++
	}
	out := strings.Join(strings.Fields(string(runes[best:end])), " ")
	if best > 0 {
		out = "…" + out
	}
	if end < len(runes) {
		out += "…"
	}
	return out
}
