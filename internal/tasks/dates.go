package tasks

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// When is a parsed due moment. HasTime is false for date-only dues.
type When struct {
	At      time.Time
	HasTime bool
}

// DateParser finds natural-language dates inside a line of text.
// DayFirst decides how "03/04" reads (3 April when true).
type DateParser struct {
	DayFirst bool
}

var (
	reISO      = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)
	reNumeric  = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})(?:/(\d{2,4}))?\b`)
	reDayMonth = regexp.MustCompile(`\b(\d{1,2})(?:st|nd|rd|th)?\s+(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\b`)
	reMonthDay = regexp.MustCompile(`\b(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b`)
	// A weekday tied to next week: "next week's friday", "friday next week",
	// "next week on fri". Checked before reRelative, whose "next week" alone
	// means Monday and would leave "'s friday" behind in the task.
	reWeekOf   = regexp.MustCompile(`\b(?:next week(?:'s|’s|s)?\s+(?:on\s+)?(` + weekdayNames + `)|(` + weekdayNames + `)\s+(?:of\s+)?next week)\b`)
	reRelative = regexp.MustCompile(`\b(day after tomorrow|tomorrow|tmrw|today|tonight|end of next week|end of next month|next week|end of (?:the |this )?week|end of (?:the |this )?month)\b`)
	reInN      = regexp.MustCompile(`\bin (\d+|a|an|one|two|three|four|five) (day|days|week|weeks)\b`)
	reWeekday  = regexp.MustCompile(`\b(?:(next|this)\s+)?(monday|tuesday|wednesday|thursday|friday|saturday|sunday)\b`)
	// Short weekday names collide with words ("sat", "sun", "wed"), so they
	// only count after a scheduling preposition.
	reWeekdayShort = regexp.MustCompile(`\b(?:by|on|due|until|before|next|this)\s+(mon|tue|tues|wed|thu|thur|thurs|fri|sat|sun)\b`)
	reTime12       = regexp.MustCompile(`\b(?:at\s+)?(\d{1,2})(?::([0-5]\d))?\s*(am|pm)\b`)
	reTime24       = regexp.MustCompile(`\b(?:at\s+)?([01]?\d|2[0-3]):([0-5]\d)\b`)
	reNoon         = regexp.MustCompile(`\b(?:at\s+)?(noon|midday)\b`)
	// Words left dangling once the date is cut out: "essay is due ⟨date⟩" → "essay".
	reConnector = regexp.MustCompile(`(?i)\s*\b(?:(?:is|are|was|were)\s+)?(?:by|on|due|until|before|at)\s*$`)
)

// weekdayNames: full names first, so "friday" isn't matched as "fri".
const weekdayNames = `monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tues|tue|wed|thurs|thur|thu|fri|sat|sun`

var months = map[string]time.Month{
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7,
	"aug": 8, "sep": 9, "sept": 9, "oct": 10, "nov": 11, "dec": 12,
}

var weekdays = map[string]time.Weekday{
	"sunday": 0, "sun": 0, "monday": 1, "mon": 1, "tuesday": 2, "tue": 2, "tues": 2,
	"wednesday": 3, "wed": 3, "thursday": 4, "thu": 4, "thur": 4, "thurs": 4,
	"friday": 5, "fri": 5, "saturday": 6, "sat": 6,
}

var smallNumbers = map[string]int{"a": 1, "an": 1, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5}

// Find returns the due moment mentioned in text and the text with the
// date words removed. ok is false when no date was found.
func (p DateParser) Find(text string, now time.Time) (when When, rest string, ok bool) {
	lower := strings.ToLower(text)
	var spans [][2]int
	day, hasDay := p.findDay(lower, now, &spans)
	hour, minute, hasTime := findTime(lower, &spans)

	if !hasDay && !hasTime {
		return When{}, text, false
	}
	if !hasDay {
		day = startOfDay(now)
		if hour*60+minute <= now.Hour()*60+now.Minute() {
			day = day.AddDate(0, 0, 1) // "at 9am" said at 10am means tomorrow
		}
	}
	if !hasTime && strings.Contains(lower, "tonight") {
		hour, hasTime = 20, true
	}
	at := day
	if hasTime {
		at = time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, now.Location())
	}
	return When{At: at, HasTime: hasTime}, removeSpans(text, spans), true
}

func (p DateParser) findDay(s string, now time.Time, spans *[][2]int) (time.Time, bool) {
	today := startOfDay(now)
	loc := now.Location()

	if m := reISO.FindStringSubmatchIndex(s); m != nil {
		y, _ := strconv.Atoi(s[m[2]:m[3]])
		mo, _ := strconv.Atoi(s[m[4]:m[5]])
		d, _ := strconv.Atoi(s[m[6]:m[7]])
		*spans = append(*spans, [2]int{m[0], m[1]})
		return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc), true
	}
	if m := reWeekOf.FindStringSubmatchIndex(s); m != nil {
		name := ""
		if m[2] >= 0 {
			name = s[m[2]:m[3]]
		} else {
			name = s[m[4]:m[5]]
		}
		*spans = append(*spans, [2]int{m[0], m[1]})
		monday := nextWeekday(today, time.Monday, false) // next week starts here
		return monday.AddDate(0, 0, (int(weekdays[name])+6)%7), true
	}
	if m := reRelative.FindStringSubmatchIndex(s); m != nil {
		*spans = append(*spans, [2]int{m[0], m[1]})
		switch word := s[m[2]:m[3]]; {
		case word == "today" || word == "tonight":
			return today, true
		case word == "tomorrow" || word == "tmrw":
			return today.AddDate(0, 0, 1), true
		case word == "day after tomorrow":
			return today.AddDate(0, 0, 2), true
		case word == "end of next week": // that week's Friday
			return nextWeekday(today, time.Monday, false).AddDate(0, 0, 4), true
		case word == "end of next month":
			return time.Date(today.Year(), today.Month()+2, 0, 0, 0, 0, 0, loc), true
		case word == "next week":
			return nextWeekday(today, time.Monday, false), true
		case strings.HasSuffix(word, "week"):
			return nextWeekday(today, time.Friday, true), true
		default: // end of month
			return time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, loc), true
		}
	}
	if m := reInN.FindStringSubmatchIndex(s); m != nil {
		n, err := strconv.Atoi(s[m[2]:m[3]])
		if err != nil {
			n = smallNumbers[s[m[2]:m[3]]]
		}
		if strings.HasPrefix(s[m[4]:m[5]], "week") {
			n *= 7
		}
		*spans = append(*spans, [2]int{m[0], m[1]})
		return today.AddDate(0, 0, n), true
	}
	if m := reDayMonth.FindStringSubmatchIndex(s); m != nil {
		d, _ := strconv.Atoi(s[m[2]:m[3]])
		*spans = append(*spans, [2]int{m[0], m[1]})
		return upcoming(today, months[s[m[4]:m[5]]], d), true
	}
	if m := reMonthDay.FindStringSubmatchIndex(s); m != nil {
		d, _ := strconv.Atoi(s[m[4]:m[5]])
		*spans = append(*spans, [2]int{m[0], m[1]})
		return upcoming(today, months[s[m[2]:m[3]]], d), true
	}
	if m := reNumeric.FindStringSubmatchIndex(s); m != nil {
		a, _ := strconv.Atoi(s[m[2]:m[3]])
		b, _ := strconv.Atoi(s[m[4]:m[5]])
		d, mo := a, b
		if !p.DayFirst {
			d, mo = b, a
		}
		if mo >= 1 && mo <= 12 && d >= 1 && d <= 31 {
			*spans = append(*spans, [2]int{m[0], m[1]})
			if m[6] >= 0 {
				y, _ := strconv.Atoi(s[m[6]:m[7]])
				if y < 100 {
					y += 2000
				}
				return time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc), true
			}
			return upcoming(today, time.Month(mo), d), true
		}
	}
	if m := reWeekday.FindStringSubmatchIndex(s); m != nil {
		*spans = append(*spans, [2]int{m[0], m[1]})
		forceNext := m[2] >= 0 && s[m[2]:m[3]] == "next"
		return nextWeekday(today, weekdays[s[m[4]:m[5]]], !forceNext), true
	}
	if m := reWeekdayShort.FindStringSubmatchIndex(s); m != nil {
		*spans = append(*spans, [2]int{m[2], m[3]})
		return nextWeekday(today, weekdays[s[m[2]:m[3]]], true), true
	}
	return time.Time{}, false
}

func findTime(s string, spans *[][2]int) (hour, minute int, ok bool) {
	if m := reTime12.FindStringSubmatchIndex(s); m != nil {
		hour, _ = strconv.Atoi(s[m[2]:m[3]])
		if m[4] >= 0 {
			minute, _ = strconv.Atoi(s[m[4]:m[5]])
		}
		if hour >= 1 && hour <= 12 {
			if s[m[6]:m[7]] == "pm" && hour != 12 {
				hour += 12
			} else if s[m[6]:m[7]] == "am" && hour == 12 {
				hour = 0
			}
			*spans = append(*spans, [2]int{m[0], m[1]})
			return hour, minute, true
		}
	}
	if m := reTime24.FindStringSubmatchIndex(s); m != nil {
		hour, _ = strconv.Atoi(s[m[2]:m[3]])
		minute, _ = strconv.Atoi(s[m[4]:m[5]])
		*spans = append(*spans, [2]int{m[0], m[1]})
		return hour, minute, true
	}
	if m := reNoon.FindStringIndex(s); m != nil {
		*spans = append(*spans, [2]int{m[0], m[1]})
		return 12, 0, true
	}
	return 0, 0, false
}

// nextWeekday returns the next occurrence of wd. With allowToday, today
// counts when it matches.
func nextWeekday(today time.Time, wd time.Weekday, allowToday bool) time.Time {
	delta := (int(wd) - int(today.Weekday()) + 7) % 7
	if delta == 0 && !allowToday {
		delta = 7
	}
	return today.AddDate(0, 0, delta)
}

// upcoming resolves a month/day without a year to its next occurrence.
func upcoming(today time.Time, mo time.Month, d int) time.Time {
	t := time.Date(today.Year(), mo, d, 0, 0, 0, 0, today.Location())
	if t.Before(today) {
		t = t.AddDate(1, 0, 0)
	}
	return t
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// removeSpans cuts the matched date phrases (and a dangling "by"/"on"
// before each) out of text. Matching ran on a lowercased copy, which has
// identical byte offsets for the ASCII patterns we match.
func removeSpans(text string, spans [][2]int) string {
	for i := 0; i < len(spans); i++ { // sort descending so cuts keep offsets valid
		for j := i + 1; j < len(spans); j++ {
			if spans[j][0] > spans[i][0] {
				spans[i], spans[j] = spans[j], spans[i]
			}
		}
	}
	for _, sp := range spans {
		if sp[1] > len(text) {
			continue
		}
		head := reConnector.ReplaceAllString(text[:sp[0]], "")
		text = head + text[sp[1]:]
	}
	return strings.Join(strings.Fields(text), " ")
}
