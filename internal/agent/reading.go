package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"thynote/internal/notes"
	"thynote/internal/search"
	"thynote/internal/textengine"
)

// Reading notes of any length, through textengine: search returns the
// passages that match (with where they are), and read_note reads a note
// whole when it fits, else one part at a time or around some words. What
// a tool returns is sized to the model's budget, so nothing is silently
// cut off: every partial answer says what's left and how to get it.

type budgetKey struct{}

// withBudget tells tools how many characters of output the model can take.
func withBudget(ctx context.Context, chars int) context.Context {
	return context.WithValue(ctx, budgetKey{}, chars)
}

// budgetOf is the output budget for this call (DefaultLimits' when unset).
func budgetOf(ctx context.Context) int {
	if b, ok := ctx.Value(budgetKey{}).(int); ok && b > 0 {
		return b
	}
	return DefaultLimits().MaxToolOutput
}

// readOverhead is room kept for read_note's header, outline and notice.
const readOverhead = 900

func readNote(d Deps) Tool {
	type in struct {
		ID   string `json:"id"`
		Part int    `json:"part"`
		Find string `json:"find"`
	}
	return Tool{
		Name: "read_note", Effect: Read, Egress: true,
		Description: "Read one note by id, as Markdown: the whole note, or for a long one a part of it. " +
			"find=\"words\" reads around where those words are; part=N reads part N.",
		Params: `{"type":"object","properties":{"id":{"type":"string"},` +
			`"find":{"type":"string","description":"words to read around, in a long note"},` +
			`"part":{"type":"integer","description":"which part of a long note, from 1"}},"required":["id"]}`,
		Describe: func(ctx context.Context, raw json.RawMessage) string {
			a, _ := args[in](raw)
			label := "Read note " + noteLabel(ctx, d, a.ID)
			switch {
			case a.Find != "":
				return label + fmt.Sprintf(" around “%s”", a.Find)
			case a.Part > 0:
				return label + fmt.Sprintf(", part %d", a.Part)
			}
			return label
		},
		Run: func(ctx context.Context, raw json.RawMessage) (Result, error) {
			a, err := args[in](raw)
			if err != nil {
				return Result{}, err
			}
			n, err := findNote(ctx, d, a.ID)
			if err != nil {
				return Result{}, err
			}
			ref := []Ref{{NoteID: n.ID, Title: n.Title, Role: "read"}}
			head := fmt.Sprintf("Title: %s\nFolder: %s\nUpdated: %s\n", orUntitled(n.Title), n.Folder, time.UnixMilli(n.UpdatedAt).Format("2006-01-02 15:04"))
			text := noteText(n)
			room := max(budgetOf(ctx)-readOverhead, 1000)
			doc := textengine.Split(text, 0)
			if doc.Fits(room) {
				return Result{Output: head + "\n" + text + "\n\n" + dataNotice, Refs: ref}, nil
			}
			return Result{Output: head + readPart(doc, a.Part, a.Find, room) + "\n\n" + dataNotice, Refs: ref}, nil
		},
	}
}

// readPart is read_note for a note too long to read at once.
func readPart(doc textengine.Doc, part int, find string, room int) string {
	parts := doc.Parts(room)
	var w textengine.Window
	var b strings.Builder
	fmt.Fprintf(&b, "Length: %d characters, too long to read at once, so it's in %d parts.\n", len(doc.Text), len(parts))
	found := false
	if find != "" {
		if off, ok := doc.Locate(find); ok {
			w, found = doc.Around(off, room), true
			fmt.Fprintf(&b, "Found “%s” %s. This is the text around it", find, doc.Where(off))
		} else {
			fmt.Fprintf(&b, "None of the words in “%s” are in this note. ", find)
		}
	}
	if !found {
		if part < 1 || part > len(parts) {
			if part > len(parts) {
				fmt.Fprintf(&b, "There is no part %d. ", part)
			}
			part = 1
		}
		w = parts[part-1]
		fmt.Fprintf(&b, "This is part %d of %d", part, len(parts))
	}
	fmt.Fprintf(&b, " (characters %d–%d, %s).\n\n", w.Start+1, w.End, doc.Where(w.Start))
	if w.Start > 0 {
		b.WriteString("[…earlier text not shown…]\n\n")
	}
	b.WriteString(doc.Text[w.Start:w.End])
	if w.End < len(strings.TrimRight(doc.Text, " \n\t")) {
		b.WriteString("\n\n[…more text follows…]")
	}

	b.WriteString("\n\n(")
	if !found && part < len(parts) {
		fmt.Fprintf(&b, "Next: read_note with part=%d. ", part+1)
	}
	b.WriteString("To read around something specific, call read_note with find=\"a few words\".)")
	if outline := doc.Outline(room, 14); len(outline) > 1 {
		b.WriteString("\nOutline (part: where):")
		for _, e := range outline {
			fmt.Fprintf(&b, "\n%d: %s", e.Part, e.Label)
		}
	}
	return b.String()
}

// passagesPerNote is how many matching places search shows in one note.
const passagesPerNote = 3

// hitPassages are the places in a note that match a query, with where each
// is ("under “Nov 4.”, 66% through"), within about room characters. The
// passages matching best come first; weaker ones are left out.
func hitPassages(n notes.Note, query string, h search.Hit, room int) []string {
	doc := textengine.Split(noteText(n), 0)
	if len(doc.Passages) == 0 {
		return nil
	}
	ranked := doc.Rank(query, h.Chunks)
	if len(ranked) == 0 {
		// Matched by title or tags only: show how the note starts.
		ranked = []textengine.Hit{{Passage: 0, Score: 1}}
	}
	var picked []textengine.Hit
	for _, r := range ranked {
		if len(picked) == passagesPerNote || r.Score < ranked[0].Score/2 {
			break
		}
		picked = append(picked, r)
	}
	each := max(room/len(picked), 160)
	var out []string
	for _, r := range picked {
		p := doc.Passages[r.Passage]
		text := doc.Text[p.Start:p.End]
		if len([]rune(text)) > each {
			// Keep the part of the passage around the match.
			if around := passage(text, query, each); around != "" {
				text = around
			} else {
				text = clipText(text, each)
			}
		}
		where := ""
		if len(doc.Passages) > 1 {
			where = doc.Where(p.Start+matchIn(doc.Text[p.Start:p.End], query)) + ": "
		}
		out = append(out, where+strings.Join(strings.Fields(text), " "))
	}
	return out
}

// matchIn is where in text the first of the query's words is (0 if none),
// so an address points at the match, not at the start of its passage.
func matchIn(text, query string) int {
	lower := strings.ToLower(text)
	best := -1
	for _, t := range textengine.Terms(query) {
		if i := strings.Index(lower, t); i >= 0 && (best < 0 || i < best) {
			best = i
		}
	}
	return max(best, 0)
}
