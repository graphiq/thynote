package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"thynote/internal/llm"
)

// Changing the right note. The message carries the open note's id (and
// those of notes from earlier turns), so "this note" works without a
// search. But a note the user names has no id until it's looked up, and
// small models take the id in front of them instead: with a note open,
// "delete my note called Index notes" went for the open one every time, and
// so did renames, moves and additions. Wording in the prompt doesn't stop
// that, so code compares the note a tool is about to change with the one
// the request names. On a mismatch the model is told once, with the right
// id if there is one. If it insists, the user decides, on a card that says
// which note it is.
//
// It only speaks up when the request clearly means another note; anything
// unclear goes through as before.

// inView is what a request can reach without looking it up.
type inView struct {
	ids    []string // the open note and notes from earlier turns
	titles bool     // a local model may be shown titles the user didn't write
	told   bool     // the model has been told about a mismatch in this run
}

func newInView(sc Scene, p llm.Profile) *inView {
	v := &inView{titles: p.Locality == llm.Local}
	if sc.Open != nil {
		v.ids = append(v.ids, sc.Open.NoteID)
	}
	for _, r := range sc.Recent {
		v.ids = append(v.ids, r.NoteID)
	}
	return v
}

type inViewKey struct{}

func withInView(ctx context.Context, v *inView) context.Context {
	return context.WithValue(ctx, inViewKey{}, v)
}

// mismatch is a tool aimed at a note the user didn't ask about.
type mismatch struct {
	advice string // for the model
	reason string // for the user, on the approval card
}

// checked makes a tool that changes a note compare it with the request.
func checked(d Deps, t Tool) Tool {
	t.Mismatch = func(ctx context.Context, raw json.RawMessage) *mismatch {
		v, _ := ctx.Value(inViewKey{}).(*inView)
		var a struct {
			ID string `json:"id"`
		}
		if v == nil || len(v.ids) == 0 || json.Unmarshal(raw, &a) != nil {
			return nil
		}
		n, err := findNote(ctx, d, a.ID)
		if err != nil || !slices.Contains(v.ids, n.ID) {
			return nil
		}
		all, err := d.Notes.Scan(ctx, 0, 5000)
		if err != nil {
			return nil
		}
		others := make([]Ref, 0, len(all))
		for _, o := range all {
			if o.ID != n.ID {
				others = append(others, Ref{NoteID: o.ID, Title: o.Title})
			}
		}
		meant, ok := otherNote(requestText(ctx), t.Name, n.Title, others)
		if !ok {
			return nil
		}
		return &mismatch{advice: meant.advice(t.Name, v.titles), reason: meant.reason(n.Title)}
	}
	return t
}

// meantNote is the note a request seems to be about, when it isn't the target.
type meantNote struct {
	words string // how the user put it
	named bool   // by its exact title
	notes []Ref  // what it could be
}

func (m meantNote) advice(tool string, titles bool) string {
	const head = "Error: nothing was changed. That id isn't the note the user asked about. "
	if len(m.notes) == 1 && (titles || m.named) {
		return head + fmt.Sprintf("They mean %q: call %s again with id=%s.", m.notes[0].Title, tool, m.notes[0].NoteID)
	}
	if len(m.notes) == 0 || !(titles || m.named) {
		return head + fmt.Sprintf("Find the note with search_notes, then call %s with its id. If there is no such note, say so.", tool)
	}
	var b strings.Builder
	for _, n := range m.notes {
		fmt.Fprintf(&b, "\n- %q id=%s", n.Title, n.NoteID)
	}
	return head + "Notes with a matching title:" + b.String() +
		fmt.Sprintf("\nCall %s again with the id of the one they mean, or find it with search_notes.", tool)
}

func (m meantNote) reason(target string) string {
	return fmt.Sprintf("You asked about “%s”, but this would change “%s”.", clipText(m.words, 60), orUntitled(target))
}

var (
	// The request points at what's on screen.
	thisNote = regexp.MustCompile(`\b(this|the open|the current|currently open) (note|page|one|document|file)\b|\bhere\b`)
	pronoun  = regexp.MustCompile(`\b(this|it|that|its)\b`)
	// "the guitar note", "my old budget notes"
	someNote = regexp.MustCompile(`\b(?:the|my|our|that) ((?:[^\s.,;:!?]+ ){1,5}?)notes?\b`)
	// Where what the note is turned into, or moved to, begins.
	becomes = regexp.MustCompile(`\s(to|into|in|as|under)\s`)
	// A title after one of these is a source or a destination, not the note
	// being deleted, renamed or moved ("I copied it into Index notes").
	aside     = regexp.MustCompile(`\b(to|into|in|from|with|like|about|as|under)( (my|the|a|note|notes|called|named|titled))*\W*$`)
	asideEdit = regexp.MustCompile(`\b(from|with|like|about)( (my|the|a|note|notes|called|named|titled))*\W*$`)
)

// notNames are words of a request that don't say which note it's about.
var notNames = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`delete remove erase trash bin throw away get rid drop discard rename retitle change move put file
		note notes title name called named titled folder page document one ones could would open opened current currently whole entire same
		last latest previous recent first new other empty don't dont need anymore longer from into under`) {
		notNames[w] = true
	}
}

func nameWords(s string) []string {
	return slices.DeleteFunc(keyWords(s), func(w string) bool { return notNames[w] || askWords[w] })
}

// otherNote reports whether a request is about a note other than the target,
// and which.
func otherNote(request, tool, target string, others []Ref) (meantNote, bool) {
	text := normText(request)
	if thisNote.MatchString(text) {
		return meantNote{}, false
	}
	edits := tool == "append_to_note" || tool == "replace_in_note" || tool == "rewrite_note"
	skip := aside
	if edits {
		skip = asideEdit
	}
	if names(text, target, skip) {
		return meantNote{}, false
	}

	// By title. A longer title wins over one inside it ("Budget 2026", "Budget").
	var named []Ref
	for _, o := range others {
		if names(text, o.Title, skip) {
			named = append(named, o)
		}
	}
	longest := 0
	for _, o := range named {
		longest = max(longest, len(normText(o.Title)))
	}
	named = slices.DeleteFunc(named, func(o Ref) bool { return len(normText(o.Title)) < longest })
	if len(named) > 0 {
		return meantNote{words: named[0].Title, named: true, notes: named}, true
	}

	// In other words: "the guitar note", or for "delete the rollout draft",
	// the request itself up to where it says what should happen.
	words, explicit := "", false
	for _, m := range someNote.FindAllStringSubmatchIndex(text, -1) {
		if w := text[m[2]:m[3]]; len(nameWords(w)) > 0 && !skip.MatchString(text[:m[0]]) {
			words, explicit = strings.TrimSpace(w), true
			break
		}
	}
	if !explicit && !edits && !pronoun.MatchString(text) {
		words = text
		if tool != "delete_note" {
			if at := becomes.FindStringIndex(text); at != nil {
				words = text[:at[0]]
			}
		}
	}
	want := nameWords(words)
	if len(want) == 0 || shared(want, target) > 0 {
		return meantNote{}, false
	}
	var near []Ref
	best := 0
	for _, o := range others {
		switch n := shared(want, o.Title); {
		case n == 0 || n < best:
		case n > best:
			best, near = n, []Ref{o}
		case len(near) < 3:
			near = append(near, o)
		}
	}
	if len(near) == 0 && !explicit {
		return meantNote{}, false
	}
	if explicit {
		words += " note"
	} else {
		words = strings.Join(want, " ")
	}
	return meantNote{words: words, notes: near}, true
}

// names reports whether text holds the title as whole words, other than as
// an aside. Titles made only of filler ("Notes") don't count.
func names(text, title string, aside *regexp.Regexp) bool {
	title = normText(title)
	if len(nameWords(title)) == 0 {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], title)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(title)
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if !wordRune(before) && !wordRune(after) && !aside.MatchString(text[:i]) {
			return true
		}
		from = end
	}
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// shared counts the words a title has in common with want.
func shared(want []string, title string) int {
	have, n := keyWords(title), 0
	for _, w := range want {
		if slices.ContainsFunc(have, func(h string) bool { return sameWord(h, w) }) {
			n++
		}
	}
	return n
}
