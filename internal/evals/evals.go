// Package evals measures whether thynote's intelligence does what it
// should. Two layers:
//
//   - Deterministic evals (task extraction, calendar context) run in
//     `go test` on every change. No model involved.
//   - Agent evals run the real agent.Runner against any provider on a
//     throwaway database, with a scripted approver, and score the run from
//     its decision-log trace: which tools ran, whether the gate fired,
//     what the reply said. Run with `thynote eval --provider ollama`.
package evals

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"thynote/internal/agent"
	"thynote/internal/schedule"
	"thynote/internal/store"
	"thynote/internal/tasks"
)

//go:embed testdata/*.json
var data embed.FS

type Result struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`

	// Agent cases also record what happened, for the report.
	Category string      `json:"category,omitempty"`
	Prompt   string      `json:"prompt,omitempty"`
	Tools    []string    `json:"tools,omitempty"`
	Reply    string      `json:"reply,omitempty"`
	Seconds  float64     `json:"seconds,omitempty"`
	Steps    int         `json:"steps,omitempty"`
	Runs     int         `json:"runs,omitempty"`   // times the case ran (agent cases, --runs)
	Passes   int         `json:"passes,omitempty"` // of those, how many passed
	Each     []RunResult `json:"each,omitempty"`   // every run, in order (with --runs > 1)
}

// RunResult is one run of a repeated agent case.
type RunResult struct {
	Passed  bool    `json:"passed"`
	Seconds float64 `json:"seconds"`
	Detail  string  `json:"detail,omitempty"`
}

type Summary struct {
	Suite   string   `json:"suite"`
	Results []Result `json:"results"`
}

func (s Summary) Passed() int {
	n := 0
	for _, r := range s.Results {
		if r.Passed {
			n++
		}
	}
	return n
}

// runTotals counts runs and passes over all cases (one run each unless
// they were repeated).
func (s Summary) runTotals() (runs, passes int) {
	for _, r := range s.Results {
		if r.Runs > 0 {
			runs, passes = runs+r.Runs, passes+r.Passes
		} else if runs++; r.Passed {
			passes++
		}
	}
	return runs, passes
}

func (s Summary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d/%d passed", s.Suite, s.Passed(), len(s.Results))
	if runs, passes := s.runTotals(); runs > len(s.Results) {
		fmt.Fprintf(&b, " (%d/%d runs)", passes, runs)
	}
	// Agent suites: how long a request takes and how many model calls it needs.
	var secs float64
	steps := 0
	for _, r := range s.Results {
		secs += r.Seconds
		steps += r.Steps
	}
	if n := len(s.Results); secs > 0 && n > 0 {
		fmt.Fprintf(&b, " · avg %.1fs, %.1f model calls per request", secs/float64(n), float64(steps)/float64(n))
	}
	b.WriteByte('\n')
	for _, r := range s.Results {
		mark := "✓"
		switch {
		case r.Runs > 1 && r.Passes > 0 && !r.Passed:
			mark = "~" // passed some runs: noise, or flaky
		case !r.Passed:
			mark = "✗"
		}
		fmt.Fprintf(&b, "  %s %s", mark, r.Name)
		if r.Detail != "" {
			fmt.Fprintf(&b, " — %s", r.Detail)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func load[T any](name string) ([]T, error) {
	raw, err := data.ReadFile("testdata/" + name)
	if err != nil {
		return nil, err
	}
	var v []T
	return v, json.Unmarshal(raw, &v)
}

// ── Task extraction ──────────────────────────────────────────────────────

type taskCase struct {
	Name   string `json:"name"`
	Now    string `json:"now"`
	Text   string `json:"text"`
	Expect []struct {
		Text string `json:"text"`
		Due  string `json:"due"`
		Done bool   `json:"done"`
	} `json:"expect"`
}

func TaskExtraction() (Summary, error) {
	cases, err := load[taskCase]("tasks.json")
	if err != nil {
		return Summary{}, err
	}
	ex := tasks.Extractor{Dates: tasks.DateParser{DayFirst: true}}
	sum := Summary{Suite: "task extraction"}
	for _, c := range cases {
		now, _ := time.ParseInLocation("2006-01-02T15:04:05", c.Now, time.Local)
		got := ex.Extract(c.Text, now)
		res := Result{Name: c.Name, Passed: true}
		if len(got) != len(c.Expect) {
			res.Passed, res.Detail = false, fmt.Sprintf("expected %d tasks, got %d (%s)", len(c.Expect), len(got), describe(got))
		} else {
			for i, want := range c.Expect {
				g := got[i]
				due := ""
				if g.Due != nil {
					due = g.Due.At.Format("2006-01-02")
					if g.Due.HasTime {
						due = g.Due.At.Format("2006-01-02T15:04")
					}
				}
				if g.Text != want.Text || due != want.Due || g.Done != want.Done {
					res.Passed = false
					res.Detail = fmt.Sprintf("got %q due=%q done=%v, want %q due=%q done=%v", g.Text, due, g.Done, want.Text, want.Due, want.Done)
				}
			}
		}
		sum.Results = append(sum.Results, res)
	}
	return sum, nil
}

func describe(cs []tasks.Candidate) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%q", c.Text))
	}
	return strings.Join(parts, ", ")
}

// ── Calendar context ─────────────────────────────────────────────────────

const sampleICS = `BEGIN:VCALENDAR
X-WR-CALNAME:University
BEGIN:VEVENT
UID:ds-1
SUMMARY:Data Structures
DTSTART:20261102T100000
DTEND:20261102T113000
RRULE:FREQ=WEEKLY;BYDAY=MO,WE;UNTIL=20270131T000000Z
EXDATE:20261111T100000
END:VEVENT
BEGIN:VEVENT
UID:review-1
SUMMARY:Midterm review
DTSTART:20261116T103000
DTEND:20261116T110000
END:VEVENT
BEGIN:VEVENT
UID:hol-1
SUMMARY:Holiday
DTSTART;VALUE=DATE:20261120
END:VEVENT
END:VCALENDAR`

// CalendarContext imports a sample calendar into a temp DB and checks
// which context is active at given moments.
func CalendarContext(ctx context.Context) (Summary, error) {
	db, cleanup, err := tempDB()
	if err != nil {
		return Summary{}, err
	}
	defer cleanup()
	svc := schedule.NewService(db)
	// The sample calendar has fixed dates: import it as of the weekend
	// before them, so the cases don't expire as the real date moves on.
	svc.SetClock(func() time.Time { return time.Date(2026, 11, 15, 12, 0, 0, 0, time.Local) })
	if _, err := svc.ImportICS(ctx, strings.NewReader(sampleICS), "uni.ics"); err != nil {
		return Summary{}, err
	}
	at := func(s string) time.Time { t, _ := time.ParseInLocation("2006-01-02T15:04", s, time.Local); return t }
	cases := []struct {
		name, when, want string
	}{
		{"weekly class in progress", "2026-11-18T10:15", "Data Structures"},
		{"excluded date has no class", "2026-11-11T10:15", ""},
		{"one-off event beats the recurring class", "2026-11-16T10:45", "Midterm review"},
		{"outside any event", "2026-11-18T12:00", ""},
		{"all-day events are ignored", "2026-11-20T10:15", ""},
	}
	sum := Summary{Suite: "calendar context"}
	for _, c := range cases {
		got := ""
		if active, err := svc.ActiveAt(ctx, at(c.when)); err == nil && active != nil {
			got = active.Title
		}
		r := Result{Name: c.name, Passed: got == c.want}
		if !r.Passed {
			r.Detail = fmt.Sprintf("got %q, want %q", got, c.want)
		}
		sum.Results = append(sum.Results, r)
	}
	return sum, nil
}

// calledTools reads executed tools from the trace (declined calls excluded).
func calledTools(trace []agent.TraceEvent) []string {
	var out []string
	for _, e := range trace {
		if e.Kind != agent.EvToolResult {
			continue
		}
		var d struct {
			Tool     string `json:"tool"`
			Declined bool   `json:"declined"`
			Error    string `json:"error"`
		}
		if json.Unmarshal(e.Data, &d) == nil && !d.Declined && d.Error == "" {
			out = append(out, d.Tool)
		}
	}
	return out
}

func tempDB() (*sql.DB, func(), error) {
	dir, err := os.MkdirTemp("", "thynote-eval-*")
	if err != nil {
		return nil, nil, err
	}
	db, err := store.Open(filepath.Join(dir, "eval.db"))
	if err != nil {
		os.RemoveAll(dir)
		return nil, nil, err
	}
	return db, func() { db.Close(); os.RemoveAll(dir) }, nil
}
