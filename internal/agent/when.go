package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"thynote/internal/search"
)

// Searches that name a time ("what did I write today", "the trip notes from
// last week"). Models pass these to search_notes as they are; searching for
// the words "last week" finds nothing, and small models then give up instead
// of calling list_notes (qwen3:8b went from 3/3 to 0/3 on such a case when
// one more tool was offered, and ignored a hint pointing to list_notes).
// So search_notes reads the time out of the query itself, with the same
// parser every tool uses (timespan.go), and filters by when notes were
// edited.

// queryFiller are words left over once the time is cut out of a query that
// don't say what to look for ("what did I write ⟨today⟩").
var queryFiller = regexp.MustCompile(`(?i)\b(?:what|which|did|do|i|me|my|show|list|find|get|all|any|the|a|notes?|wrote|write|written|writing|edit(?:ed)?|work(?:ed)?|changed?|made|created?|added|from|on|in|during|since|at|for|of|have|has|stuff|things?|anything|something|summari[sz]e|summary)\b`)

// timedQuery splits a query into the words to search for and the time it
// names. ok is false if it names no time.
func timedQuery(query string, sp func(string) (Span, int, int, bool)) (words string, span Span, ok bool) {
	span, i, j, ok := sp(query)
	if !ok {
		return query, Span{}, false
	}
	// What's left once the time is cut out, minus words that don't say what
	// to look for ("give me a quick summary of what I wrote ⟨today⟩").
	rest := query[:i] + " " + query[j:]
	terms := keyTerms(queryFiller.ReplaceAllString(rest, " "))
	return strings.Join(terms, " "), span, true
}

// editedIn lists the notes edited in a span, newest first, with the start
// of each, as search results.
func editedIn(ctx context.Context, d Deps, span Span, prefix string) Result {
	var since int64
	if !span.From.IsZero() {
		since = span.From.UnixMilli()
	}
	list, err := d.Notes.Scan(ctx, since, 200)
	if err != nil {
		return Result{Output: "No matching notes."}
	}
	var b strings.Builder
	var refs []Ref
	total := 0
	for _, n := range list {
		if !span.To.IsZero() && n.UpdatedAt >= span.To.UnixMilli() {
			continue
		}
		if total++; len(refs) == 10 {
			continue
		}
		fmt.Fprintf(&b, "- id=%s title=%q folder=%q updated=%s\n  %s\n", n.ID, orUntitled(n.Title), n.Folder, editedAt(n.UpdatedAt), clipText(strings.Join(strings.Fields(n.Text), " "), 300))
		refs = append(refs, Ref{NoteID: n.ID, Title: n.Title, Role: "found"})
	}
	if len(refs) == 0 {
		return Result{Output: prefix + "No notes were edited " + span.Label + "."}
	}
	head := fmt.Sprintf("%d note(s) edited %s (newest first; call read_note for the full text):\n", total, span.Label)
	if total > len(refs) {
		head = fmt.Sprintf("%d notes were edited %s; the newest %d (call read_note for the full text, or list_notes for all of them):\n", total, span.Label, len(refs))
	}
	return Result{Output: prefix + head + b.String(), Refs: refs}
}

// inSpan keeps the hits edited in a span.
func inSpan(hits []search.Hit, span Span) []search.Hit {
	var out []search.Hit
	for _, h := range hits {
		if (span.From.IsZero() || h.UpdatedAt >= span.From.UnixMilli()) && (span.To.IsZero() || h.UpdatedAt < span.To.UnixMilli()) {
			out = append(out, h)
		}
	}
	return out
}
