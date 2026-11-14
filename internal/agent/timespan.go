package agent

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Every tool that filters by time takes the same kind of argument: the
// user's own words ("today", "Friday", "next 3 days", "last month",
// "2026-11-01 to 2026-11-07"). Turning words into dates happens here, in
// code, because small models get date arithmetic wrong: given ISO dates and
// "now", qwen3:8b would call last week's task upcoming. The model only has
// to copy the phrase.

// Span is a stretch of time, [From, To). A zero From has no start, a zero
// To no end. Label says it in words, with the dates it resolved to.
type Span struct {
	From, To time.Time
	Label    string
}

// Contains reports whether t falls in the span.
func (s Span) Contains(t time.Time) bool {
	return (s.From.IsZero() || !t.Before(s.From)) && (s.To.IsZero() || t.Before(s.To))
}

// Open reports whether the span filters nothing ("any time").
func (s Span) Open() bool { return s.From.IsZero() && s.To.IsZero() }

// lean decides which way an ambiguous day points: "Friday" is the last one
// for notes edited, the next one for tasks due and events.
type lean int

const (
	past lean = iota
	future
)

const overdueLabel = "overdue (due before now)"

// spanHint is what a tool description says its time argument accepts.
const spanHint = `in words: "today", "tomorrow", "this week", "next 7 days", "last month", "Friday", "November", a date like 2026-11-20, or "2026-11-01 to 2026-11-07"`

var spanUnclear = `couldn't read the time %q. Use words like today, tomorrow, yesterday, this week, next 7 days, last month, Friday, November, a date (2026-11-20) or a range ("2026-11-01 to 2026-11-07")`

var numberWords = map[string]int{"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10, "few": 3, "couple of": 2}

var monthNames = map[string]time.Month{
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4, "may": 5,
	"jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "sept": 9, "september": 9,
	"oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12,
}

var weekdayNames = map[string]time.Weekday{
	"sunday": 0, "sun": 0, "monday": 1, "mon": 1, "tuesday": 2, "tue": 2, "tues": 2,
	"wednesday": 3, "wed": 3, "thursday": 4, "thu": 4, "thurs": 4, "friday": 5, "fri": 5, "saturday": 6, "sat": 6,
}

const (
	reNum     = `(\d+|an?|one|two|three|four|five|six|seven|eight|nine|ten|few|couple of)`
	reUnit    = `(minute|min|hour|hr|day|week|month)s?`
	reMonth   = `(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`
	reWeekday = `(monday|tuesday|wednesday|thursday|friday|saturday|sunday)`
)

// A rule turns one kind of phrase into a span. inText marks rules safe to
// look for inside a search query; a bare month name ("may") or weekday is
// too often an ordinary word there.
type rule struct {
	re     *regexp.Regexp
	inText bool
	span   func(m []string, now time.Time, l lean) Span
}

func r(pattern string, inText bool, f func(m []string, now time.Time, l lean) Span) rule {
	return rule{regexp.MustCompile(`(?i)\b(?:` + pattern + `)\b`), inText, f}
}

var rules = []rule{
	r(`any ?time|ever|all time|any|all`, false, func([]string, time.Time, lean) Span { return Span{Label: "any time"} }),
	r(`overdue|past due|late`, false, func(_ []string, now time.Time, _ lean) Span {
		return Span{To: now, Label: overdueLabel}
	}),
	r(`day after tomorrow`, true, func(_ []string, now time.Time, _ lean) Span { return day(now, 2) }),
	r(`today|tonight|this (?:morning|afternoon|evening)`, true, func(_ []string, now time.Time, _ lean) Span { return day(now, 0) }),
	r(`tomorrow|tmrw`, true, func(_ []string, now time.Time, _ lean) Span { return day(now, 1) }),
	r(`yesterday|last night`, true, func(_ []string, now time.Time, _ lean) Span { return day(now, -1) }),
	r(`(?:this|current) week`, true, func(_ []string, now time.Time, _ lean) Span { return week(now, 0, "this week") }),
	r(`next week`, true, func(_ []string, now time.Time, _ lean) Span { return week(now, 1, "next week") }),
	r(`last week|previous week`, true, func(_ []string, now time.Time, _ lean) Span { return week(now, -1, "last week") }),
	r(`(?:this |the )?weekend`, false, func(_ []string, now time.Time, _ lean) Span {
		d0 := midnight(now)
		sat := d0.AddDate(0, 0, (int(time.Saturday)-int(d0.Weekday())+7)%7)
		if d0.Weekday() == time.Sunday {
			sat = d0.AddDate(0, 0, -1)
		}
		return labelled(sat, sat.AddDate(0, 0, 2), "the weekend")
	}),
	r(`(?:this|current) month`, true, func(_ []string, now time.Time, _ lean) Span { return month(now, 0, "this month") }),
	r(`next month`, true, func(_ []string, now time.Time, _ lean) Span { return month(now, 1, "next month") }),
	r(`last month|previous month`, true, func(_ []string, now time.Time, _ lean) Span { return month(now, -1, "last month") }),
	r(`(?:this|current) year`, true, func(_ []string, now time.Time, _ lean) Span {
		y := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, now.Location())
		return Span{From: y, To: y.AddDate(1, 0, 0), Label: fmt.Sprint(now.Year())}
	}),
	// "next 3 days", "within two weeks", "coming week"
	r(`(?:next|coming|upcoming|within(?: the next)?|in the next) `+reNum+` `+reUnit, true, func(m []string, now time.Time, _ lean) Span {
		n, unit := amount(m[1]), m[2]
		return ahead(now, n, unit)
	}),
	r(`(?:the )?(?:coming|upcoming) week|soon|upcoming|coming up|next few days`, true, func(_ []string, now time.Time, _ lean) Span {
		return ahead(now, 7, "day")
	}),
	// "last 3 days", "past two weeks", "in the last hour"
	r(`(?:last|past|previous|in the last|in the past|within the last) `+reNum+` `+reUnit, true, func(m []string, now time.Time, _ lean) Span {
		return behind(now, amount(m[1]), m[2])
	}),
	r(`(?:in the )?(?:last|past) (minute|min|hour|hr|day|week|month)`, true, func(m []string, now time.Time, _ lean) Span {
		return behind(now, 1, m[1])
	}),
	r(`recent(?:ly)?|latest|lately|last few days|past few days`, true, func(_ []string, now time.Time, _ lean) Span {
		return behind(now, 3, "day")
	}),
	// "in 3 days", "in two weeks": that day.
	r(`in `+reNum+` (day|week)s?`, true, func(m []string, now time.Time, _ lean) Span {
		n := amount(m[1])
		if strings.HasPrefix(strings.ToLower(m[2]), "week") {
			n *= 7
		}
		return day(now, n)
	}),
	// "3 days ago", "a week ago": that day.
	r(reNum+` (day|week)s? ago`, true, func(m []string, now time.Time, _ lean) Span {
		n := amount(m[1])
		if strings.HasPrefix(strings.ToLower(m[2]), "week") {
			n *= 7
		}
		return day(now, -n)
	}),
	r(`(\d{4})-(\d{1,2})-(\d{1,2})(?:[t ][0-9:]+)?`, true, func(m []string, now time.Time, _ lean) Span {
		y, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		d, _ := strconv.Atoi(m[3])
		return dayAt(time.Date(y, time.Month(mo), d, 0, 0, 0, 0, now.Location()), now)
	}),
	// "20 November", "20th nov 2026", "november 20", "nov 20th"
	r(`(\d{1,2})(?:st|nd|rd|th)?(?: of)? `+reMonth+`\.?(?:,? (\d{4}))?`, true, func(m []string, now time.Time, _ lean) Span {
		d, _ := strconv.Atoi(m[1])
		return dayAt(dateNear(now, monthNames[strings.ToLower(m[2])], d, m[3]), now)
	}),
	r(reMonth+`\.? (\d{1,2})(?:st|nd|rd|th)?(?:,? (\d{4}))?`, true, func(m []string, now time.Time, _ lean) Span {
		d, _ := strconv.Atoi(m[2])
		return dayAt(dateNear(now, monthNames[strings.ToLower(m[1])], d, m[3]), now)
	}),
	// "last friday", "next monday", "friday"
	r(`(?:(last|next|this|on) )?`+reWeekday, false, func(m []string, now time.Time, l lean) Span {
		return weekday(now, weekdayNames[strings.ToLower(m[2])], strings.ToLower(m[1]), l)
	}),
	r(`(?:last|next|this|on) `+reWeekday, true, func(m []string, now time.Time, l lean) Span {
		word := strings.ToLower(strings.Fields(m[0])[0])
		return weekday(now, weekdayNames[strings.ToLower(m[1])], word, l)
	}),
	// "november", "in march 2026"
	r(`(?:(?:in|during) )?`+reMonth+`(?: (\d{4}))?`, false, func(m []string, now time.Time, l lean) Span {
		return monthNamed(now, monthNames[strings.ToLower(m[1])], m[2], l)
	}),
	r(`(?:in|during|since|from) `+reMonth+`(?: (\d{4}))?`, true, func(m []string, now time.Time, l lean) Span {
		return monthNamed(now, monthNames[strings.ToLower(m[1])], m[2], l)
	}),
}

// rangeSep splits "X to Y", "between X and Y", "X - Y", "X..Y".
var rangeSep = regexp.MustCompile(`(?i)^\s*(?:from |between )?(.+?)\s*(?: to | until | till | through | and |\.\.| - | – )\s*(.+?)\s*$`)
var openRange = regexp.MustCompile(`(?i)^\s*(since|after|from|before|until|till|by)\s+(.+?)\s*$`)

// parseSpan reads a whole time phrase, as given to a tool. An empty phrase
// is no filter. The error tells the model what it can write instead.
func parseSpan(phrase string, now time.Time, l lean) (Span, error) {
	p := strings.TrimSpace(strings.Trim(strings.TrimSpace(phrase), `"'.`))
	if p == "" {
		return Span{}, nil
	}
	if s, ok := whole(p, now, l); ok {
		return s, nil
	}
	if m := openRange.FindStringSubmatch(p); m != nil {
		if s, ok := whole(m[2], now, l); ok {
			switch strings.ToLower(m[1]) {
			case "since", "from":
				return Span{From: s.From, Label: "since " + s.Label}, nil
			case "after":
				return Span{From: s.To, Label: "after " + s.Label}, nil
			case "by":
				return Span{To: s.To, Label: "by " + s.Label}, nil
			default:
				return Span{To: s.From, Label: "before " + s.Label}, nil
			}
		}
	}
	if m := rangeSep.FindStringSubmatch(p); m != nil {
		a, okA := whole(m[1], now, l)
		b, okB := whole(m[2], now, l)
		if okA && okB && !a.From.IsZero() && b.To.After(a.From) {
			return labelled(a.From, b.To, ""), nil
		}
	}
	return Span{}, fmt.Errorf(spanUnclear, phrase)
}

// whole matches p against the rules, requiring a rule to cover all of it
// (bar filler words like "due" or "the").
func whole(p string, now time.Time, l lean) (Span, bool) {
	p = strings.TrimSpace(filler.ReplaceAllString(strings.TrimSpace(p), ""))
	for _, ru := range rules {
		loc := ru.re.FindStringSubmatchIndex(p)
		if loc == nil || loc[0] != 0 || loc[1] != len(p) {
			continue
		}
		return ru.span(groups(p, loc), now, l), true
	}
	return Span{}, false
}

var filler = regexp.MustCompile(`(?i)^(?:due |edited |written |from |on |for |the |in the |during )+|(?: only)$`)

// findSpan looks for a time phrase inside free text, like a search query
// ("what did I write last week"). Only unambiguous phrases count.
func findSpan(text string, now time.Time, l lean) (Span, bool) {
	s, _, _, ok := spanIn(text, now, l)
	return s, ok
}

// spanIn is findSpan that also says where the phrase is: text[start:end].
// The earliest phrase wins; at the same place, the longest.
func spanIn(text string, now time.Time, l lean) (s Span, start, end int, ok bool) {
	start = -1
	for _, ru := range rules {
		if !ru.inText {
			continue
		}
		loc := ru.re.FindStringSubmatchIndex(text)
		if loc == nil || (start >= 0 && (loc[0] > start || loc[0] == start && loc[1] <= end)) {
			continue
		}
		s, start, end = ru.span(groups(text, loc), now, l), loc[0], loc[1]
	}
	return s, start, end, start >= 0
}

func groups(s string, loc []int) []string {
	out := make([]string, len(loc)/2)
	for i := range out {
		if loc[2*i] >= 0 {
			out[i] = s[loc[2*i]:loc[2*i+1]]
		}
	}
	return out
}

func amount(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	return numberWords[strings.ToLower(s)]
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func day(now time.Time, offset int) Span {
	return dayAt(midnight(now).AddDate(0, 0, offset), now)
}

// dayAt is one calendar day, labelled relative to now when close.
func dayAt(d time.Time, now time.Time) Span {
	d = midnight(d)
	return Span{From: d, To: d.AddDate(0, 0, 1), Label: dayName(d, now)}
}

// dayName says a day the way a person would: "today (Sat 14 Nov)",
// "tomorrow (Sun 15 Nov)", "Tue 17 Nov", "Mon 4 Jan 2027".
func dayName(d, now time.Time) string {
	d0 := midnight(now)
	date := d.Format("Mon 2 Jan")
	if d.Year() != now.Year() {
		date = d.Format("Mon 2 Jan 2006")
	}
	switch daysBetween(d0, d) {
	case 0:
		return "today (" + date + ")"
	case 1:
		return "tomorrow (" + date + ")"
	case -1:
		return "yesterday (" + date + ")"
	}
	return date
}

func week(now time.Time, offset int, name string) Span {
	d0 := midnight(now)
	mon := d0.AddDate(0, 0, -((int(d0.Weekday())+6)%7)+7*offset)
	return labelled(mon, mon.AddDate(0, 0, 7), name)
}

func month(now time.Time, offset int, name string) Span {
	first := time.Date(now.Year(), now.Month()+time.Month(offset), 1, 0, 0, 0, 0, now.Location())
	return Span{From: first, To: first.AddDate(0, 1, 0), Label: name + " (" + first.Format("January 2006") + ")"}
}

func monthNamed(now time.Time, mo time.Month, year string, l lean) Span {
	y := now.Year()
	if year != "" {
		y, _ = strconv.Atoi(year)
	} else if l == past && mo > now.Month() {
		y-- // "notes from December", said in November: last December
	} else if l == future && mo < now.Month() {
		y++
	}
	first := time.Date(y, mo, 1, 0, 0, 0, 0, now.Location())
	return Span{From: first, To: first.AddDate(0, 1, 0), Label: first.Format("January 2006")}
}

// dateNear places a day and month without a year in the nearest year.
func dateNear(now time.Time, mo time.Month, d int, year string) time.Time {
	if year != "" {
		y, _ := strconv.Atoi(year)
		return time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	}
	best := time.Date(now.Year(), mo, d, 0, 0, 0, 0, now.Location())
	for _, y := range []int{now.Year() - 1, now.Year() + 1} {
		c := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
		if absDur(c.Sub(now)) < absDur(best.Sub(now)) {
			best = c
		}
	}
	return best
}

func absDur(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

func weekday(now time.Time, wd time.Weekday, word string, l lean) Span {
	d0 := midnight(now)
	delta := (int(wd) - int(d0.Weekday()) + 7) % 7 // days until the next one, 0 = today
	switch {
	case word == "next":
		if delta == 0 {
			delta = 7
		}
	case word == "last":
		delta -= 7
		if delta == 0 {
			delta = -7
		}
	case delta == 0: // "Friday" on a Friday: today
	case l == past:
		delta -= 7
	}
	return dayAt(d0.AddDate(0, 0, delta), now)
}

func unitDur(unit string) (time.Duration, int) {
	switch u := strings.ToLower(unit); {
	case strings.HasPrefix(u, "min"):
		return time.Minute, 0
	case strings.HasPrefix(u, "h"):
		return time.Hour, 0
	case strings.HasPrefix(u, "week"):
		return 0, 7
	case strings.HasPrefix(u, "month"):
		return 0, 30
	}
	return 0, 1
}

func ahead(now time.Time, n int, unit string) Span {
	if n <= 0 {
		n = 1
	}
	if dur, _ := unitDur(unit); dur > 0 {
		return Span{From: now, To: now.Add(time.Duration(n) * dur), Label: fmt.Sprintf("the next %d %s", n, plural(unit, n))}
	}
	_, days := unitDur(unit)
	end := midnight(now).AddDate(0, 0, n*days+1) // through the end of the last day
	return Span{From: now, To: end, Label: fmt.Sprintf("the next %d days (until %s)", n*days, end.AddDate(0, 0, -1).Format("Mon 2 Jan"))}
}

func behind(now time.Time, n int, unit string) Span {
	if n <= 0 {
		n = 1
	}
	if dur, _ := unitDur(unit); dur > 0 {
		return Span{From: now.Add(-time.Duration(n) * dur), Label: fmt.Sprintf("the last %d %s", n, plural(unit, n))}
	}
	_, days := unitDur(unit)
	return Span{From: now.AddDate(0, 0, -n*days), Label: fmt.Sprintf("the last %d days", n*days)}
}

func plural(unit string, n int) string {
	u := strings.TrimSuffix(strings.ToLower(unit), "s")
	switch u {
	case "min":
		u = "minute"
	case "hr":
		u = "hour"
	}
	if n == 1 {
		return u
	}
	return u + "s"
}

// labelled names a span of whole days: "this week (Mon 9 – Sun 15 Nov)".
func labelled(from, to time.Time, name string) Span {
	last := to.AddDate(0, 0, -1)
	dates := from.Format("Mon 2 Jan") + " – " + last.Format("Mon 2 Jan")
	if from.Month() == last.Month() {
		dates = from.Format("Mon 2") + " – " + last.Format("Mon 2 Jan")
	}
	if name == "" {
		return Span{From: from, To: to, Label: dates}
	}
	return Span{From: from, To: to, Label: name + " (" + dates + ")"}
}

// daysBetween counts calendar days from a to b (rounded, so a DST change
// in between doesn't turn 1 day into 0).
func daysBetween(a, b time.Time) int {
	return int(math.Round(midnight(b).Sub(midnight(a)).Hours() / 24))
}

// relDay says how far a moment is from now in days, for task and event
// lines: "today", "tomorrow", "in 3 days", "2 days ago".
func relDay(t, now time.Time) string {
	n := daysBetween(now, t)
	switch {
	case n == 0:
		return "today"
	case n == 1:
		return "tomorrow"
	case n == -1:
		return "yesterday"
	case n > 1:
		return fmt.Sprintf("in %d days", n)
	}
	return fmt.Sprintf("%d days ago", -n)
}
