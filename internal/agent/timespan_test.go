package agent

import (
	"testing"
	"time"
)

// Saturday 14 November 2026, 15:00.
var spanNow = time.Date(2026, 11, 14, 15, 0, 0, 0, time.UTC)

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

func TestParseSpan(t *testing.T) {
	cases := []struct {
		phrase   string
		l        lean
		from, to time.Time
	}{
		{"today", future, d(2026, 11, 14), d(2026, 11, 15)},
		{"due tomorrow", future, d(2026, 11, 15), d(2026, 11, 16)},
		{"yesterday", past, d(2026, 11, 13), d(2026, 11, 14)},
		{"this week", future, d(2026, 11, 9), d(2026, 11, 16)},
		{"next week", future, d(2026, 11, 16), d(2026, 11, 23)},
		{"last week", past, d(2026, 11, 2), d(2026, 11, 9)},
		{"this weekend", future, d(2026, 11, 14), d(2026, 11, 16)},
		{"this month", future, d(2026, 11, 1), d(2026, 12, 1)},
		{"last month", past, d(2026, 10, 1), d(2026, 11, 1)},
		{"next 3 days", future, spanNow, d(2026, 11, 18)},
		{"within two weeks", future, spanNow, d(2026, 11, 29)},
		{"soon", future, spanNow, d(2026, 11, 22)},
		{"in 3 days", future, d(2026, 11, 17), d(2026, 11, 18)},
		{"2 days ago", past, d(2026, 11, 12), d(2026, 11, 13)},
		{"Friday", future, d(2026, 11, 20), d(2026, 11, 21)},
		{"Friday", past, d(2026, 11, 13), d(2026, 11, 14)},
		{"saturday", past, d(2026, 11, 14), d(2026, 11, 15)},
		{"next monday", future, d(2026, 11, 16), d(2026, 11, 17)},
		{"last tuesday", past, d(2026, 11, 10), d(2026, 11, 11)},
		{"2026-11-20", future, d(2026, 11, 20), d(2026, 11, 21)},
		{"2026-11-20T09:00", future, d(2026, 11, 20), d(2026, 11, 21)},
		{"20 November", future, d(2026, 11, 20), d(2026, 11, 21)},
		{"nov 3rd", past, d(2026, 11, 3), d(2026, 11, 4)},
		{"3 jan", future, d(2027, 1, 3), d(2027, 1, 4)}, // nearest 3 January
		{"December", past, d(2025, 12, 1), d(2026, 1, 1)},
		{"in march 2026", past, d(2026, 3, 1), d(2026, 4, 1)},
		{"2026-11-01 to 2026-11-07", past, d(2026, 11, 1), d(2026, 11, 8)},
		{"between monday and wednesday", future, d(2026, 11, 16), d(2026, 11, 19)},
		{"overdue", future, time.Time{}, spanNow},
		{"before Friday", future, time.Time{}, d(2026, 11, 20)},
		{"by Friday", future, time.Time{}, d(2026, 11, 21)},
		{"any time", future, time.Time{}, time.Time{}},
		{"", future, time.Time{}, time.Time{}},
	}
	for _, c := range cases {
		s, err := parseSpan(c.phrase, spanNow, c.l)
		if err != nil {
			t.Errorf("%q: %v", c.phrase, err)
			continue
		}
		if !s.From.Equal(c.from) || !s.To.Equal(c.to) {
			t.Errorf("%q: got %v – %v (%s), want %v – %v", c.phrase, s.From, s.To, s.Label, c.from, c.to)
		}
	}
	// Last N is relative to now.
	if s, _ := parseSpan("last 3 hours", spanNow, past); !s.From.Equal(spanNow.Add(-3*time.Hour)) || !s.To.IsZero() {
		t.Errorf("last 3 hours: %v", s)
	}
}

func TestParseSpanRejectsNonsense(t *testing.T) {
	for _, p := range []string{"whenever the moon is full", "13/11", "the trip"} {
		if _, err := parseSpan(p, spanNow, future); err == nil {
			t.Errorf("%q parsed", p)
		}
	}
}

func TestFindSpanInQuery(t *testing.T) {
	if s, ok := findSpan("what did I write last week about the trip", spanNow, past); !ok || !s.From.Equal(d(2026, 11, 2)) {
		t.Fatalf("%v %v", s, ok)
	}
	// Ordinary words that are also dates don't count.
	for _, q := range []string{"notes I may need", "march of progress", "sunday roast recipe"} {
		if s, ok := findSpan(q, spanNow, past); ok {
			t.Errorf("%q found %v", q, s.Label)
		}
	}
}

func TestLabels(t *testing.T) {
	if s, _ := parseSpan("tomorrow", spanNow, future); s.Label != "tomorrow (Sun 15 Nov)" {
		t.Error(s.Label)
	}
	if s, _ := parseSpan("this week", spanNow, future); s.Label != "this week (Mon 9 – Sun 15 Nov)" {
		t.Error(s.Label)
	}
	if got := relDay(d(2026, 11, 12), spanNow); got != "2 days ago" {
		t.Error(got)
	}
}
