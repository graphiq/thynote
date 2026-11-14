package agent

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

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
	// Open tasks first: "the milk task" means the one still to do, unless
	// only a finished one matches (reopening it).
	var open, done []tasks.Task
	words := strings.ToLower(strings.Trim(ref, `"'“”`))
	for _, t := range list {
		if t.ID == ref {
			return t, nil
		}
		if ref == "" || !(strings.Contains(strings.ToLower(t.Text), words) || hasWords(t.Text, words)) {
			continue
		}
		if t.Done {
			done = append(done, t)
		} else {
			open = append(open, t)
		}
	}
	matches := open
	if len(matches) == 0 {
		matches = done
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		// Models often pass the user's sentence ("I emailed the landlord").
		// Point at the tasks that share words, so the next try has an id.
		if near := closestTasks(list, ref, 3); len(near) > 0 {
			var b strings.Builder
			for _, t := range near {
				fmt.Fprintf(&b, "\n- %q id=%s", t.Text, t.ID)
			}
			return tasks.Task{}, fmt.Errorf("no task has the id or text %q. Tasks that share words with it:%s\nIf one of these is what the user means, call again with its id", ref, b.String())
		}
		return tasks.Task{}, fmt.Errorf("no task has the id or text %q; call list_tasks to get its id", ref)
	}
	return tasks.Task{}, fmt.Errorf("%d tasks match %q; call list_tasks and pass the id of the one you mean", len(matches), ref)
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

type scoredTask struct {
	t      tasks.Task
	shared int // key words in common
	score  int
}

// rankTasks scores tasks by the words they share with text ("emailed"
// counts for "email"), best first, open before finished. Tasks sharing no
// words are left out.
func rankTasks(list []tasks.Task, text string) []scoredTask {
	want := keyWords(text)
	var out []scoredTask
	for _, t := range list {
		shared := 0
		for _, w := range keyWords(t.Text) {
			for _, q := range want {
				if sameWord(w, q) {
					shared++
					break
				}
			}
		}
		if shared > 0 {
			score := 2 * shared
			if !t.Done {
				score++
			}
			out = append(out, scoredTask{t, shared, score})
		}
	}
	slices.SortStableFunc(out, func(a, b scoredTask) int { return b.score - a.score })
	return out
}

// closestTasks is the best n of rankTasks.
func closestTasks(list []tasks.Task, text string, n int) []tasks.Task {
	var best []tasks.Task
	for i, s := range rankTasks(list, text) {
		if i == n {
			break
		}
		best = append(best, s.t)
	}
	return best
}

// clearMatch is the task text plainly means: the only one sharing words
// with it, or one sharing two or more words and more than any other.
func clearMatch(list []tasks.Task, text string) (tasks.Task, bool) {
	r := rankTasks(list, text)
	switch {
	case len(r) == 1:
		return r[0].t, true
	case len(r) > 1 && r[0].shared >= 2 && r[0].shared > r[1].shared:
		return r[0].t, true
	}
	return tasks.Task{}, false
}

var stopWords = map[string]bool{
	"i": true, "me": true, "my": true, "you": true, "can": true, "the": true, "a": true, "an": true, "to": true, "of": true,
	"it": true, "that": true, "this": true, "and": true, "or": true, "off": true, "on": true, "in": true, "for": true, "is": true,
	"was": true, "be": true, "just": true, "already": true, "please": true, "task": true, "tasks": true, "check": true, "tick": true,
	"mark": true, "done": true, "did": true, "have": true, "has": true, "about": true, "with": true, "at": true, "now": true,
}

// keyWords are the words of s worth comparing: lower case, no punctuation,
// no filler.
func keyWords(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if !stopWords[w] && len([]rune(w)) > 1 {
			out = append(out, w)
		}
	}
	return out
}

// sameWord: equal, or one is the start of the other and long enough to
// mean it ("email" / "emailed", "renew" / "renewal").
func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	return len(short) >= 4 && strings.HasPrefix(long, short)
}
