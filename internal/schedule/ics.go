package schedule

import (
	"bufio"
	"io"
	"strings"
	"time"
	_ "time/tzdata" // IANA zones on Windows, where the OS doesn't ship them
)

// vevent is the subset of an iCalendar VEVENT we use.
type vevent struct {
	UID        string
	Summary    string
	Start, End time.Time
	AllDay     bool
	RRule      string
	ExDates    []time.Time
	RecurID    *time.Time // this event overrides one occurrence of UID
	Cancelled  bool
}

type calendar struct {
	Name   string
	Events []vevent
}

// parseICS reads an RFC 5545 calendar. It is lenient: malformed events are
// skipped rather than failing the whole import, since exports from real
// calendar apps are rarely perfect.
func parseICS(r io.Reader) (calendar, error) {
	var cal calendar
	var cur *vevent
	var duration time.Duration
	for _, line := range unfold(r) {
		name, params, value := splitLine(line)
		switch {
		case name == "BEGIN" && value == "VEVENT":
			cur, duration = &vevent{}, 0
		case name == "END" && value == "VEVENT":
			if cur != nil && !cur.Start.IsZero() {
				if cur.End.IsZero() {
					cur.End = cur.Start.Add(duration)
					if duration == 0 && cur.AllDay {
						cur.End = cur.Start.AddDate(0, 0, 1)
					}
				}
				cal.Events = append(cal.Events, *cur)
			}
			cur = nil
		case name == "X-WR-CALNAME" && cur == nil:
			cal.Name = unescape(value)
		case cur == nil:
			continue
		case name == "UID":
			cur.UID = value
		case name == "SUMMARY":
			cur.Summary = unescape(value)
		case name == "DTSTART":
			cur.Start, cur.AllDay = parseTime(value, params)
		case name == "DTEND":
			cur.End, _ = parseTime(value, params)
		case name == "DURATION":
			duration = parseDuration(value)
		case name == "RRULE":
			cur.RRule = value
		case name == "EXDATE":
			for _, v := range strings.Split(value, ",") {
				if t, _ := parseTime(v, params); !t.IsZero() {
					cur.ExDates = append(cur.ExDates, t)
				}
			}
		case name == "RECURRENCE-ID":
			if t, _ := parseTime(value, params); !t.IsZero() {
				cur.RecurID = &t
			}
		case name == "STATUS":
			cur.Cancelled = value == "CANCELLED"
		}
	}
	return cal, nil
}

// unfold joins RFC 5545 continuation lines (leading space or tab).
func unfold(r io.Reader) []string {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	var lines []string
	for sc.Scan() {
		l := strings.TrimRight(sc.Text(), "\r")
		if len(l) > 0 && (l[0] == ' ' || l[0] == '\t') && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
			continue
		}
		lines = append(lines, l)
	}
	return lines
}

// splitLine parses "NAME;PARAM=x;P2=y:value".
func splitLine(line string) (name string, params map[string]string, value string) {
	colon := indexUnquoted(line, ':')
	if colon < 0 {
		return "", nil, ""
	}
	head, value := line[:colon], line[colon+1:]
	parts := strings.Split(head, ";")
	name = strings.ToUpper(parts[0])
	params = map[string]string{}
	for _, p := range parts[1:] {
		if k, v, ok := strings.Cut(p, "="); ok {
			params[strings.ToUpper(k)] = strings.Trim(v, `"`)
		}
	}
	return name, params, value
}

func indexUnquoted(s string, c byte) int {
	quoted := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			quoted = !quoted
		case c:
			if !quoted {
				return i
			}
		}
	}
	return -1
}

// parseTime handles DATE, floating, UTC ("Z") and TZID date-times.
// Unknown TZIDs (e.g. Outlook's Windows zone names) fall back to local time.
func parseTime(v string, params map[string]string) (t time.Time, allDay bool) {
	v = strings.TrimSpace(v)
	if params["VALUE"] == "DATE" || len(v) == 8 {
		t, err := time.ParseInLocation("20060102", v, time.Local)
		if err != nil {
			return time.Time{}, false
		}
		return t, true
	}
	if strings.HasSuffix(v, "Z") {
		t, _ = time.Parse("20060102T150405Z", v)
		return t.Local(), false
	}
	loc := time.Local
	if tz := params["TZID"]; tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	t, _ = time.ParseInLocation("20060102T150405", v, loc)
	return t.Local(), false
}

// parseDuration handles the common "PT1H30M" / "P1D" forms.
func parseDuration(v string) time.Duration {
	v = strings.TrimPrefix(strings.ToUpper(v), "+")
	if !strings.HasPrefix(v, "P") {
		return 0
	}
	var d time.Duration
	num := 0
	inTime := false
	for _, r := range v[1:] {
		switch {
		case r >= '0' && r <= '9':
			num = num*10 + int(r-'0')
		case r == 'T':
			inTime = true
		case r == 'W':
			d += time.Duration(num) * 7 * 24 * time.Hour
			num = 0
		case r == 'D':
			d += time.Duration(num) * 24 * time.Hour
			num = 0
		case r == 'H' && inTime:
			d += time.Duration(num) * time.Hour
			num = 0
		case r == 'M' && inTime:
			d += time.Duration(num) * time.Minute
			num = 0
		case r == 'S' && inTime:
			d += time.Duration(num) * time.Second
			num = 0
		}
	}
	return d
}

func unescape(s string) string {
	return strings.NewReplacer(`\n`, " ", `\N`, " ", `\,`, ",", `\;`, ";", `\\`, `\`).Replace(s)
}
