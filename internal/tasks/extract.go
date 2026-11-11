package tasks

import (
	"crypto/sha1"
	"encoding/hex"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Candidate is a task found in a note's text.
type Candidate struct {
	Text        string
	Due         *When
	Done        bool
	Fingerprint string
	Checkbox    bool // came from a checkbox, whose state is the source of truth
}

// Extractor turns note text into task candidates using explicit signals
// only: checkboxes, TODO markers, intent phrases, and due/deadline lines.
// Precision beats recall here — a phantom task is worse than a missed one,
// and the agent can always be asked to find more.
type Extractor struct {
	Dates DateParser
}

var (
	reTodo     = regexp.MustCompile(`(?i)^(?:[-*]\s*)?todo\b[:\s-]*`)
	reIntent   = regexp.MustCompile(`(?i)^(?:[-*]\s*)?(?:remember to|don'?t forget to|need to|have to|i must|must)\s+`)
	reDeadline = regexp.MustCompile(`(?i)\b(due|deadline|submit|hand in)\b`)
)

const maxTaskLen = 200

func (e Extractor) Extract(plain string, now time.Time) []Candidate {
	var out []Candidate
	seen := map[string]bool{}
	for _, line := range units(plain) {
		text, done, sig := classify(line)
		if sig == none {
			continue
		}
		c := Candidate{Done: done, Checkbox: strings.HasPrefix(line, "[ ] ") || strings.HasPrefix(line, "[x] ")}
		if w, rest, found := e.Dates.Find(text, now); found {
			c.Due = &w
			text = rest
		} else if sig == deadline {
			continue // a "due" line without a date isn't actionable
		}
		text = tidy(text)
		if text == "" {
			continue
		}
		c.Text = text
		c.Fingerprint = fingerprint(text)
		if seen[c.Fingerprint] {
			continue
		}
		seen[c.Fingerprint] = true
		out = append(out, c)
	}
	return out
}

var reSentenceEnd = regexp.MustCompile(`([.!?])\s+`)

// units splits text into the pieces a task can live in: checkbox lines
// whole, other lines per sentence ("Lecture was fine. Remember to…").
func units(plain string) []string {
	var out []string
	for _, raw := range strings.Split(plain, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[ ] ") || strings.HasPrefix(line, "[x] ") {
			out = append(out, line)
			continue
		}
		for _, s := range strings.Split(reSentenceEnd.ReplaceAllString(line, "$1\n"), "\n") {
			if s = strings.TrimRight(strings.TrimSpace(s), "."); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// signal is the kind of evidence that made a line look like a task.
type signal int

const (
	none     signal = iota
	explicit        // checkbox, TODO, or an intent phrase
	deadline        // mentions due/deadline; only counts with a date
)

// classify decides whether a line is a task and strips its marker.
func classify(line string) (text string, done bool, sig signal) {
	switch {
	case strings.HasPrefix(line, "[ ] "):
		return line[4:], false, explicit
	case strings.HasPrefix(line, "[x] "):
		return line[4:], true, explicit
	case reTodo.MatchString(line):
		return reTodo.ReplaceAllString(line, ""), false, explicit
	case reIntent.MatchString(line):
		return reIntent.ReplaceAllString(line, ""), false, explicit
	case reDeadline.MatchString(line):
		return strings.TrimLeft(line, "-* "), false, deadline
	}
	return "", false, none
}

func tidy(s string) string {
	s = strings.Trim(strings.TrimSpace(s), ",;:-–")
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxTaskLen {
		s = string([]rune(s)[:maxTaskLen]) + "…"
	}
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// fingerprint identifies a task across edits so its done-state survives
// small rewording elsewhere in the note.
// FingerprintOf identifies the task a single line would produce ("" if
// none), the same way extraction does. Used to find a task's checkbox.
func (e Extractor) FingerprintOf(line string, now time.Time) string {
	if found := e.Extract(line, now); len(found) == 1 {
		return found[0].Fingerprint
	}
	return ""
}

func fingerprint(text string) string {
	norm := strings.Join(strings.Fields(strings.ToLower(text)), " ")
	sum := sha1.Sum([]byte(norm))
	return hex.EncodeToString(sum[:6])
}
