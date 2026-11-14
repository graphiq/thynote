package textengine

import "strings"

// Window is a stretch of the text to read: Text[Start:End], made of whole
// passages. Part counts from 1, of Parts, when it is one of the fixed parts.
type Window struct {
	Start, End  int
	Part, Parts int
}

// Parts cuts the text into consecutive windows of whole passages, each at
// most budget bytes (a passage longer than the budget is a part alone).
// The same text and budget always give the same parts, so "part 3" means
// the same thing on every call.
func (d Doc) Parts(budget int) []Window {
	var out []Window
	for i := 0; i < len(d.Passages); {
		j := i + 1
		for j < len(d.Passages) && d.Passages[j].End-d.Passages[i].Start <= budget {
			j++
		}
		out = append(out, Window{Start: d.Passages[i].Start, End: d.Passages[j-1].End})
		i = j
	}
	for k := range out {
		out[k].Part, out[k].Parts = k+1, len(out)
	}
	return out
}

// Fits reports whether the whole text fits the budget.
func (d Doc) Fits(budget int) bool { return len(strings.TrimSpace(d.Text)) <= budget }

// Around is a window of at most budget bytes holding the passage at
// offset, with about a third of the room before it and the rest after:
// what leads up to a fact matters, what follows it usually more.
func (d Doc) Around(offset, budget int) Window {
	if len(d.Passages) == 0 {
		return Window{}
	}
	i := d.PassageAt(offset)
	lo, hi := i, i
	before := budget / 3
	for lo > 0 && d.Passages[i].Start-d.Passages[lo-1].Start <= before && d.Passages[hi].End-d.Passages[lo-1].Start <= budget {
		lo--
	}
	for hi+1 < len(d.Passages) && d.Passages[hi+1].End-d.Passages[lo].Start <= budget {
		hi++
	}
	return Window{Start: d.Passages[lo].Start, End: d.Passages[hi].End}
}

// Locate finds where some words are: the start of the best passage for
// them, moved to the first of the words inside it. ok is false when none
// of the words are in the text.
func (d Doc) Locate(words string) (offset int, ok bool) {
	hits := d.Rank(words, nil)
	if len(hits) == 0 {
		return 0, false
	}
	p := d.Passages[hits[0].Passage]
	text := strings.ToLower(d.Text[p.Start:p.End])
	best := len(text)
	for _, t := range Terms(words) {
		if i := strings.Index(text, t); i >= 0 && i < best {
			best = i
		}
	}
	if best == len(text) {
		best = 0
	}
	return p.Start + best, true
}

// Entry is one line of an outline: a landmark, and the part it starts in.
type Entry struct {
	Label string
	Part  int
}

// Outline lists the text's landmarks with the part each is in, at most max
// of them, spread evenly when there are more. Text without landmarks gets
// the opening words of each part instead, so there is always something to
// navigate by.
func (d Doc) Outline(budget, max int) []Entry {
	parts := d.Parts(budget)
	partOf := func(off int) int {
		for _, w := range parts {
			if off < w.End {
				return w.Part
			}
		}
		return len(parts)
	}
	var all []Entry
	// Headings when there are any; dated or labelled lines otherwise.
	hasHeadings := false
	for _, lm := range d.Landmarks {
		hasHeadings = hasHeadings || lm.Heading
	}
	for _, lm := range d.Landmarks {
		if !hasHeadings || lm.Heading {
			all = append(all, Entry{lm.Label, partOf(lm.Offset)})
		}
	}
	if len(all) == 0 {
		for _, w := range parts {
			all = append(all, Entry{d.Opening(d.PassageAt(w.Start), 8), w.Part})
		}
	}
	if max > 0 && len(all) > max {
		picked := make([]Entry, 0, max)
		for k := 0; k < max; k++ {
			picked = append(picked, all[k*len(all)/max])
		}
		all = picked
	}
	return all
}
