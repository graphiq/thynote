package schedule

import (
	"strconv"
	"strings"
	"time"
)

type rrule struct {
	Freq     string // DAILY | WEEKLY | MONTHLY | YEARLY
	Interval int
	Count    int
	Until    time.Time
	ByDay    []time.Weekday
}

var dayCodes = map[string]time.Weekday{"SU": 0, "MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6}

func parseRRule(s string) rrule {
	r := rrule{Interval: 1}
	for _, part := range strings.Split(s, ";") {
		k, v, _ := strings.Cut(part, "=")
		switch strings.ToUpper(k) {
		case "FREQ":
			r.Freq = strings.ToUpper(v)
		case "INTERVAL":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				r.Interval = n
			}
		case "COUNT":
			r.Count, _ = strconv.Atoi(v)
		case "UNTIL":
			r.Until, _ = parseTime(v, nil)
			if len(v) == 8 { // date-only UNTIL includes that whole day
				r.Until = r.Until.AddDate(0, 0, 1)
			}
		case "BYDAY":
			for _, d := range strings.Split(v, ",") {
				// Ordinal forms like "2TU" (second Tuesday) are reduced to the
				// weekday; good enough for weekly schedules, which is what
				// context resolution cares about.
				d = strings.TrimLeft(d, "+-0123456789")
				if wd, ok := dayCodes[strings.ToUpper(d)]; ok {
					r.ByDay = append(r.ByDay, wd)
				}
			}
		}
	}
	return r
}

type occurrence struct{ Start, End time.Time }

const maxIterations = 5000

// expand lists the occurrences of ev that overlap [from, to).
func expand(ev vevent, from, to time.Time) []occurrence {
	dur := ev.End.Sub(ev.Start)
	overlaps := func(start time.Time) bool { return start.Before(to) && start.Add(dur).After(from) }
	if ev.RRule == "" {
		if overlaps(ev.Start) {
			return []occurrence{{ev.Start, ev.End}}
		}
		return nil
	}
	r := parseRRule(ev.RRule)
	excluded := func(t time.Time) bool {
		for _, x := range ev.ExDates {
			if x.Equal(t) {
				return true
			}
		}
		return false
	}

	var out []occurrence
	emitted := 0
	accept := func(t time.Time) (stop bool) {
		if t.Before(ev.Start) {
			return false
		}
		if (!r.Until.IsZero() && t.After(r.Until)) || !t.Before(to) {
			return true
		}
		emitted++ // COUNT includes excluded and out-of-window occurrences
		if !excluded(t) && overlaps(t) {
			out = append(out, occurrence{t, t.Add(dur)})
		}
		return r.Count > 0 && emitted >= r.Count
	}

	s := ev.Start
	clock := func(day time.Time) time.Time {
		return time.Date(day.Year(), day.Month(), day.Day(), s.Hour(), s.Minute(), s.Second(), 0, s.Location())
	}
	for i := 0; i < maxIterations; i++ {
		switch r.Freq {
		case "DAILY":
			t := s.AddDate(0, 0, i*r.Interval)
			if len(r.ByDay) > 0 && !hasDay(r.ByDay, t.Weekday()) {
				continue
			}
			if accept(t) {
				return out
			}
		case "WEEKLY":
			days := r.ByDay
			if len(days) == 0 {
				days = []time.Weekday{s.Weekday()}
			}
			weekStart := s.AddDate(0, 0, -int(s.Weekday())+i*7*r.Interval)
			for wd := time.Sunday; wd <= time.Saturday; wd++ {
				if hasDay(days, wd) && accept(clock(weekStart.AddDate(0, 0, int(wd)))) {
					return out
				}
			}
		case "MONTHLY", "YEARLY":
			var t time.Time
			if r.Freq == "MONTHLY" {
				t = s.AddDate(0, i*r.Interval, 0)
			} else {
				t = s.AddDate(i*r.Interval, 0, 0)
			}
			if t.Day() != s.Day() { // e.g. the 31st in a 30-day month: skipped per RFC 5545
				continue
			}
			if accept(t) {
				return out
			}
		default:
			accept(s) // unsupported frequency: keep the first occurrence
			return out
		}
	}
	return out
}

func hasDay(days []time.Weekday, d time.Weekday) bool {
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}
