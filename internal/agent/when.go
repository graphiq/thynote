package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Searches for a time rather than a topic ("what did I write today").
// Models search for the word "today", find nothing, and then too often give
// up instead of calling list_notes: qwen3:8b went from 3/3 to 0/3 on a
// held-out case when one more tool was offered, and ignored a hint
// pointing to list_notes. So search_notes answers it itself.

var whenWords = regexp.MustCompile(`(?i)\b(today|tonight|yesterday|this (?:morning|afternoon|evening|week|month)|last (?:hour|night|week|month|few days)|recent(?:ly)?|latest)\b`)

// timeWindow maps a time phrase to the edit times it means: [since, until)
// in unix ms (until 0 = now) and how to say it.
func timeWindow(query string, now time.Time) (since, until int64, label string, ok bool) {
	m := whenWords.FindString(query)
	if m == "" {
		return 0, 0, "", false
	}
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	switch w := strings.ToLower(m); {
	case w == "yesterday" || w == "last night":
		return midnight.AddDate(0, 0, -1).UnixMilli(), midnight.UnixMilli(), "yesterday", true
	case w == "last hour":
		return now.Add(-time.Hour).UnixMilli(), 0, "in the last hour", true
	case w == "this week" || w == "last week":
		return now.AddDate(0, 0, -7).UnixMilli(), 0, "in the last 7 days", true
	case w == "this month" || w == "last month":
		return now.AddDate(0, 0, -30).UnixMilli(), 0, "in the last 30 days", true
	case strings.HasPrefix(w, "recent") || w == "latest" || w == "last few days":
		return now.AddDate(0, 0, -3).UnixMilli(), 0, "in the last 3 days", true
	}
	return midnight.UnixMilli(), 0, "today", true // today, tonight, this morning…
}

// editedWhen lists the notes edited in the time a query names, with the
// start of each, as search results. ok is false if the query names no time.
func editedWhen(ctx context.Context, d Deps, query string, now time.Time) (Result, bool) {
	since, until, label, ok := timeWindow(query, now)
	if !ok {
		return Result{}, false
	}
	list, err := d.Notes.Scan(ctx, since, 50)
	if err != nil {
		return Result{}, false
	}
	var b strings.Builder
	var refs []Ref
	for _, n := range list {
		if until > 0 && n.UpdatedAt >= until {
			continue
		}
		if len(refs) == 10 {
			break
		}
		fmt.Fprintf(&b, "- id=%s title=%q folder=%q updated=%s\n  %s\n", n.ID, orUntitled(n.Title), n.Folder, editedAt(n.UpdatedAt), clipText(strings.Join(strings.Fields(n.Text), " "), 300))
		refs = append(refs, Ref{NoteID: n.ID, Title: n.Title, Role: "found"})
	}
	if len(refs) == 0 {
		return Result{Output: fmt.Sprintf("No notes contain those words, and none were edited %s.", label)}, true
	}
	return Result{Output: fmt.Sprintf("No notes contain those words. These were edited %s (newest first; call read_note for the full text):\n%s", label, b.String()), Refs: refs}, true
}
