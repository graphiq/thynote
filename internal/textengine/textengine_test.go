package textengine

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// journal is a long note without headings: dated days, with one fact
// buried in the middle.
func journal(days int, factDay int, fact string) string {
	var b strings.Builder
	for i := 1; i <= days; i++ {
		fmt.Fprintf(&b, "Nov %d. Worked on the compiler project and reviewed parsing notes. Went for a run, cooked dinner and read a little before bed.", i)
		if i == factDay {
			b.WriteString(" " + fact)
		}
		b.WriteString("\n\n")
	}
	return b.String()
}

func TestSplitCoversTextAtGoodBoundaries(t *testing.T) {
	text := journal(60, 30, "The dentist appointment is on Friday at 4:30 pm.")
	d := Split(text, 0)
	if len(d.Passages) < 10 {
		t.Fatalf("%d passages", len(d.Passages))
	}
	prev := 0
	for i, p := range d.Passages {
		if p.Start < prev || p.End <= p.Start || p.End-p.Start > PassageSize {
			t.Fatalf("passage %d: %+v (prev end %d)", i, p, prev)
		}
		// Nothing but spaces between passages: together they cover the text.
		if gap := text[prev:p.Start]; strings.TrimSpace(gap) != "" {
			t.Fatalf("text lost before passage %d: %q", i, gap)
		}
		// Each starts at a dated line, not mid-sentence.
		if !strings.HasPrefix(text[p.Start:p.End], "Nov ") {
			t.Errorf("passage %d starts mid-day: %q", i, text[p.Start:min(p.End, p.Start+30)])
		}
		prev = p.End
	}
}

func TestSplitWallOfTextCutsAtSentences(t *testing.T) {
	text := strings.Repeat("This is a sentence about nothing much at all. ", 80) // one paragraph, ~3.7 KB
	d := Split(text, 0)
	for i, p := range d.Passages[:len(d.Passages)-1] {
		if s := text[p.Start:p.End]; !strings.HasSuffix(s, ".") {
			t.Fatalf("passage %d ends mid-sentence: …%q", i, s[len(s)-20:])
		}
	}
	// No spaces at all, multi-byte (Chinese): cut at 。 and never inside a character.
	zh := strings.Repeat("我今天去了图书馆看书。", 120)
	for _, p := range Split(zh, 0).Passages {
		if s := zh[p.Start:p.End]; !utf8.ValidString(s) || !strings.HasSuffix(s, "。") {
			t.Fatalf("bad cut: …%q", s[max(0, len(s)-12):])
		}
	}
}

func TestLandmarksAndWhere(t *testing.T) {
	text := "# Trip\n\nIntro line.\n\n## Packing\n\nPassport.\n\nMonday: fly out.\n\n**Budget:** 900 euros.\n\nJust a sentence: with a colon later on."
	d := Split(text, 0)
	var got []string
	for _, lm := range d.Landmarks {
		got = append(got, lm.Label)
	}
	want := []string{"Trip", "Packing", "Monday: fly out.", "Budget"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("landmarks %q, want %q", got, want)
	}
	if w := d.Where(strings.Index(text, "Passport")); !strings.HasPrefix(w, "under “Packing”") {
		t.Fatal(w)
	}
	plain := strings.Repeat("words without any structure at all here. ", 50)
	if w := Split(plain, 0).Where(len(plain) / 2); w != "50% through" {
		t.Fatal(w)
	}
}

func TestRankFindsTheBuriedFact(t *testing.T) {
	text := journal(80, 41, "The dentist appointment is on Friday at 4:30 pm at the clinic on Rue Lumumba.")
	d := Split(text, 0)
	hits := d.Rank("When's my dentist appointment and where?", nil)
	if len(hits) == 0 {
		t.Fatal("no hits")
	}
	best := d.Passages[hits[0].Passage]
	if !strings.Contains(text[best.Start:best.End], "4:30") {
		t.Fatalf("best passage: %q", text[best.Start:best.End])
	}
	if w := d.Where(best.Start); !strings.Contains(w, "Nov 41") {
		t.Fatalf("where: %s", w)
	}
	// Loose word forms: "appointments" finds "appointment".
	if h := d.Rank("dentist appointments", nil); len(h) == 0 || h[0].Passage != hits[0].Passage {
		t.Fatal("word forms")
	}
	// A common word alone ranks below a rare one.
	if h := d.Rank("compiler dentist", nil); h[0].Passage != hits[0].Passage {
		t.Fatal("rare words should dominate")
	}
}

func TestRankUsesMeaningHints(t *testing.T) {
	text := journal(40, 25, "Mum says the tooth doctor moved my slot to Friday afternoon.")
	d := Split(text, 0)
	// The query shares no word with the passage; the meaning search's chunk
	// (the hint) does, and places the match.
	hint := "November journal\nNov 25. Worked on the compiler project and reviewed parsing notes. Went for a run, cooked dinner and read a little before bed. Mum says the tooth doctor moved my slot to Friday afternoon."
	hits := d.Rank("dentist appointment", []string{hint})
	if len(hits) == 0 || !strings.Contains(d.Text[d.Passages[hits[0].Passage].Start:d.Passages[hits[0].Passage].End], "tooth doctor") {
		t.Fatalf("%v", hits)
	}
}

func TestRankWideScripts(t *testing.T) {
	text := "我今天去了图书馆。\n\n下周五下午四点半看牙医，在市中心的诊所。\n\n晚上做饭。"
	d := Split(text, 0)
	hits := d.Rank("牙医", nil)
	if len(hits) == 0 || !strings.Contains(text[d.Passages[hits[0].Passage].Start:d.Passages[hits[0].Passage].End], "四点半") {
		t.Fatalf("%v %+v", hits, d.Passages)
	}
}

func TestPartsAroundAndLocate(t *testing.T) {
	text := journal(120, 90, "The spare key is under the blue flowerpot.")
	d := Split(text, 0)
	parts := d.Parts(3000)
	if len(parts) < 4 {
		t.Fatalf("%d parts", len(parts))
	}
	covered := 0
	for i, w := range parts {
		if w.End-w.Start > 3000 || w.Part != i+1 || w.Parts != len(parts) {
			t.Fatalf("part %d: %+v", i, w)
		}
		if i > 0 && w.Start < parts[i-1].End {
			t.Fatal("parts overlap")
		}
		covered += w.End - w.Start
	}
	if covered < len(strings.TrimSpace(text))*9/10 {
		t.Fatal("parts don't cover the text")
	}

	off, ok := d.Locate("spare key")
	if !ok || !strings.HasPrefix(text[off:], "spare key") {
		t.Fatalf("locate: %v %q", ok, text[off:min(len(text), off+20)])
	}
	w := d.Around(off, 2000)
	if w.End-w.Start > 2000 || off < w.Start || off >= w.End {
		t.Fatalf("around: %+v for %d", w, off)
	}
	if before := off - w.Start; before > 2000/2 {
		t.Fatalf("too much before the match: %d", before)
	}
	if _, ok := d.Locate("helicopter"); ok {
		t.Fatal("found a word that isn't there")
	}
}

func TestOutline(t *testing.T) {
	// Dated lines: the outline lists them, spread out, with their parts.
	d := Split(journal(100, 0, ""), 0)
	o := d.Outline(3000, 10)
	if len(o) != 10 || o[0].Label != "Nov 1." || o[0].Part != 1 || o[9].Part < 5 {
		t.Fatalf("%+v", o)
	}
	// No landmarks at all: the opening words of each part.
	plain := strings.Repeat("Nothing marks where anything is in this text, it just goes on. ", 150)
	o = Split(plain, 0).Outline(3000, 0)
	if len(o) < 3 || !strings.HasPrefix(o[0].Label, "Nothing marks") || o[1].Part != 2 {
		t.Fatalf("%+v", o)
	}
	// Headings win over dated lines when a note has both.
	mixed := "# Week 1\n\nMonday: a.\n\n# Week 2\n\nTuesday: b."
	o = Split(mixed, 0).Outline(3000, 0)
	if len(o) != 2 || o[0].Label != "Week 1" {
		t.Fatalf("%+v", o)
	}
}

// A 300 KB note: what a search pays per long note it shows.
func BenchmarkSplitAndRank300KB(b *testing.B) {
	text := journal(2500, 2000, "The dentist appointment is on Friday at 4:30 pm.")
	hint := "Nov 2000. The dentist appointment is on Friday at 4:30 pm."
	b.SetBytes(int64(len(text)))
	for i := 0; i < b.N; i++ {
		d := Split(text, 0)
		d.Rank("when is my dentist appointment", []string{hint, hint, hint})
	}
}
