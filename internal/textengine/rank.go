package textengine

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// Hit is a passage that matches a query, and how well.
type Hit struct {
	Passage int
	Score   float64
}

// Rank scores every passage against a query, best first; passages that
// match nothing are left out. Words count more when they're rare in the
// text ("dentist" over "day"), a passage with all of them more than one
// with some, and the query's words in order more still. Word forms match
// loosely ("appointment" finds "appointments", "emailed" finds "email").
//
// hints are texts a meaning search matched in this document (its chunks,
// which may not share a word with the query): a passage that holds most of
// a hint's words is where that match is, and is ranked accordingly.
func (d Doc) Rank(query string, hints []string) []Hit {
	terms := Terms(query)
	toks := make([][]string, len(d.Passages))
	for i, p := range d.Passages {
		toks[i] = Terms(d.Text[p.Start:p.End])
	}
	// How many passages hold each term: rare terms say more.
	df := make([]int, len(terms))
	for ti, t := range terms {
		for _, pt := range toks {
			if holds(pt, t) {
				df[ti]++
			}
		}
	}
	hintTerms := make([][]string, len(hints))
	for i, h := range hints {
		hintTerms[i] = Terms(h)
	}
	phrase := strings.Join(terms, " ")
	n := float64(len(d.Passages))
	var hits []Hit
	for i, pt := range toks {
		score, matched := 0.0, 0
		for ti, t := range terms {
			if df[ti] > 0 && holds(pt, t) {
				score += math.Log(1 + n/float64(df[ti]))
				matched++
			}
		}
		if len(terms) > 1 && matched == len(terms) {
			score *= 1.5
			if strings.Contains(strings.Join(pt, " "), phrase) {
				score += 2
			}
		}
		for _, ht := range hintTerms {
			if o := overlap(ht, pt); o >= 0.5 {
				score += 3 * o
			}
		}
		if score > 0 {
			hits = append(hits, Hit{i, score})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].Score > hits[b].Score })
	return hits
}

// Terms are the words of s worth matching: lower case, without punctuation
// or filler words. Text without spaces (Chinese, Japanese) is kept in runs,
// matched as substrings.
func Terms(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if stop[w] || (len([]rune(w)) < 2 && !wide(w)) {
			continue
		}
		out = append(out, w)
	}
	return out
}

// Holds reports whether terms (from Terms) contain t, the way Rank matches
// words: loosely ("appointments" holds "appointment").
func Holds(terms []string, t string) bool { return holds(terms, t) }

// holds reports whether a passage's terms contain t, loosely. Whether t is
// written without spaces is decided once here, not per word compared.
func holds(passage []string, t string) bool {
	if wide(t) {
		for _, w := range passage {
			if strings.Contains(w, t) || strings.Contains(t, w) && wide(w) {
				return true
			}
		}
		return false
	}
	for _, w := range passage {
		if w == t || sharesStem(w, t) {
			return true
		}
	}
	return false
}

// sharesStem: one starts the other and is long enough to mean it
// ("email"/"emailed", "renew"/"renewal").
func sharesStem(a, b string) bool {
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	return len(short) >= 4 && strings.HasPrefix(long, short)
}

// wide reports whether s is written without spaces between words.
func wide(s string) bool {
	// Those scripts are all 3-byte UTF-8 (lead byte 0xE0 or more): most words
	// have none, and need no table lookup.
	hasWide := false
	for i := 0; i < len(s) && !hasWide; i++ {
		hasWide = s[i] >= 0xE0
	}
	if !hasWide {
		return false
	}
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai) {
			return true
		}
	}
	return false
}

// overlap is the share of a's terms found in b.
func overlap(a, b []string) float64 {
	if len(a) == 0 {
		return 0
	}
	n := 0
	for _, t := range a {
		if holds(b, t) {
			n++
		}
	}
	return float64(n) / float64(len(a))
}

// stop are English filler words; other languages keep all their words,
// which costs little since rare words dominate the score anyway.
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be but by can could did do does for from had has have he her his how i if in
		into is it its me my of on or our she so than that the their them then there these they this to up us was we were what when
		where which who why will with would you your about any all also just not no yes some more most very did done get got`) {
		stop[w] = true
	}
}
