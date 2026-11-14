// Package textengine lets an agent work with text far larger than it can
// read at once: notes of any length, with or without structure.
//
// One idea runs through it: the passage, a few hundred characters cut at
// paragraph and sentence ends, with an address that says where it is
// ("under “Nov 4.”, 66% through"). On top of passages:
//
//   - Rank finds the passages that answer a query, so a fact buried in a
//     long note reaches the model without the rest of the note.
//   - Part and Around read a window that fits a budget, by position or
//     around some words, saying what came before and what comes next.
//   - Outline lists a note's landmarks (headings, dated or labelled lines,
//     or opening words when there are none) with the part each is in.
//
// It holds no state and calls no model: callers pass text in and get
// offsets, addresses and windows back.
package textengine

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// PassageSize is the target length of a passage, in bytes: long enough to
// hold a fact with its context, short enough that several fit a prompt.
const PassageSize = 600

// Doc is a text cut into passages, with its landmarks.
type Doc struct {
	Text      string
	Passages  []Passage
	Landmarks []Landmark
}

// Passage is Text[Start:End].
type Passage struct {
	Start, End int
}

// Landmark is a line a reader would navigate by: a heading, or a line that
// starts with a date or a label ("Nov 4.", "Monday:", "**Budget:**").
type Landmark struct {
	Offset  int
	Label   string
	Heading bool
}

// Split cuts text into passages of about size bytes (PassageSize if 0).
// Passages end at paragraph breaks when they can, else at sentence ends,
// else at a space; never inside a character. Together they cover the text.
func Split(text string, size int) Doc {
	if size <= 0 {
		size = PassageSize
	}
	d := Doc{Text: text, Landmarks: landmarks(text)}
	for start := skipSpace(text, 0); start < len(text); {
		end := cut(text, start, size, d.Landmarks)
		if e := trimEnd(text, start, end); e > start {
			d.Passages = append(d.Passages, Passage{start, e})
		}
		start = skipSpace(text, end)
	}
	return d
}

// Cut is where to end a piece of text that must be at most size bytes:
// at a paragraph break, else a sentence end, else a space, never inside a
// character. len(text) if it fits.
func Cut(text string, size int) int { return cut(text, 0, size, nil) }

// cut returns where a passage starting at start should end.
func cut(text string, start, size int, lms []Landmark) int {
	limit := start + size
	if limit >= len(text) {
		return len(text)
	}
	window := text[start:limit]
	min := size / 3
	// A landmark line starts a new passage: "Nov 5." belongs with what
	// follows it, not with the day before.
	for i := len(lms) - 1; i >= 0; i-- {
		if off := lms[i].Offset - start; off > min && off < size {
			return lms[i].Offset
		}
	}
	if i := strings.LastIndex(window, "\n\n"); i > min {
		return start + i
	}
	if i := strings.LastIndex(window, "\n"); i > min {
		return start + i
	}
	if i := lastSentenceEnd(window); i > min {
		return start + i
	}
	if i := strings.LastIndexAny(window, " \t"); i > min {
		return start + i
	}
	for limit > start && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return limit
}

// sentenceEnd matches the end of a sentence in any of the scripts notes are
// written in: Latin, Arabic (؟), and CJK (。！？, no space after).
var sentenceEnd = regexp.MustCompile(`[.!?…]["'”’)\]]*\s|[。！？؟]`)

func lastSentenceEnd(s string) int {
	locs := sentenceEnd.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return -1
	}
	return locs[len(locs)-1][1]
}

func skipSpace(s string, i int) int {
	for i < len(s) {
		r, n := utf8.DecodeRuneInString(s[i:])
		if !unicode.IsSpace(r) {
			break
		}
		i += n
	}
	return i
}

func trimEnd(s string, start, end int) int {
	for end > start {
		r, n := utf8.DecodeLastRuneInString(s[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	return end
}

var (
	headingLine = regexp.MustCompile(`^#{1,6}\s+(.+)$`)
	// A line that starts with a date or a short label, as journals and
	// running notes do: "Nov 4.", "4 Nov", "2026-11-04", "11/04", "Monday:",
	// "Day 12", "Week 3 -", "**Budget:**", "Meeting notes:".
	dateLine = regexp.MustCompile(`(?i)^\**\s*(` +
		`\d{4}-\d{1,2}-\d{1,2}|\d{1,2}[./-]\d{1,2}(?:[./-]\d{2,4})?|` +
		`(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+\d{1,2}(?:st|nd|rd|th)?|` +
		`\d{1,2}(?:st|nd|rd|th)?\s+(?:jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*|` +
		`(?:mon|tues?|wed(?:nes)?|thu(?:rs)?|fri|sat(?:ur)?|sun)(?:day)?|` +
		`(?:day|week|part|chapter|step|session)\s+\d+)\b[^\n]{0,40}`)
	// A label: one or two words and a colon ("Budget:", "Meeting notes:"),
	// or a bold one of up to five ("**Things to pack:**"). Longer runs are
	// sentences that happen to contain a colon.
	labelLine     = regexp.MustCompile(`^([\p{L}\p{N}][\p{L}\p{N}'’&/-]*(?: [\p{L}\p{N}'’&/-]+)?):(?:\s|$)`)
	boldLabelLine = regexp.MustCompile(`^\*\*([\p{L}\p{N}][\p{L}\p{N}'’&/-]*(?: [\p{L}\p{N}'’&/-]+){0,4}):?\*\*:?(?:\s|$)`)
)

func landmarks(text string) []Landmark {
	var out []Landmark
	off := 0
	for _, line := range strings.SplitAfter(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case headingLine.MatchString(trimmed):
			out = append(out, Landmark{off, clip(headingLine.FindStringSubmatch(trimmed)[1], 60), true})
		case dateLine.MatchString(trimmed):
			out = append(out, Landmark{off, clip(firstSentence(trimmed), 40), false})
		case boldLabelLine.MatchString(trimmed):
			out = append(out, Landmark{off, boldLabelLine.FindStringSubmatch(trimmed)[1], false})
		case labelLine.MatchString(trimmed):
			out = append(out, Landmark{off, labelLine.FindStringSubmatch(trimmed)[1], false})
		}
		off += len(line)
	}
	return out
}

func firstSentence(s string) string {
	s = strings.Trim(s, "*# ")
	if loc := sentenceEnd.FindStringIndex(s); loc != nil && loc[0] > 0 {
		return strings.TrimSpace(s[:loc[0]+1])
	}
	return s
}

// clip shortens s to n characters (not bytes) at a word end.
func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)[:n]
	if i := strings.LastIndex(string(r), " "); i > n/2 {
		return string(r)[:i] + "…"
	}
	return string(r) + "…"
}

// Where says where an offset is, the way a person would point at it:
// "under “Nov 4.”, 66% through", "under “## Budget”", "at the start".
func (d Doc) Where(offset int) string {
	pct := 0
	if len(d.Text) > 0 {
		pct = offset * 100 / len(d.Text)
	}
	pos := fmt.Sprintf("%d%% through", pct)
	switch {
	case pct < 5:
		pos = "at the start"
	case pct > 95:
		pos = "at the end"
	}
	if lm, ok := d.landmarkBefore(offset); ok {
		return fmt.Sprintf("under “%s”, %s", lm.Label, pos)
	}
	return pos
}

// landmarkBefore is the last landmark at or before offset.
func (d Doc) landmarkBefore(offset int) (Landmark, bool) {
	var best Landmark
	found := false
	for _, lm := range d.Landmarks {
		if lm.Offset > offset {
			break
		}
		best, found = lm, true
	}
	return best, found
}

// PassageAt is the index of the passage holding offset (the next one if
// offset falls between passages).
func (d Doc) PassageAt(offset int) int {
	for i, p := range d.Passages {
		if offset < p.End {
			return i
		}
	}
	return len(d.Passages) - 1
}

// Words opening a passage, as an anchor a model can quote back:
// "Called home in the evening; Mum…".
func (d Doc) Opening(i, words int) string {
	p := d.Passages[i]
	f := strings.Fields(d.Text[p.Start:p.End])
	if len(f) > words {
		return strings.Join(f[:words], " ") + "…"
	}
	return strings.Join(f, " ")
}
