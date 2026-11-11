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
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"thynote/internal/agent"
	"thynote/internal/llm"
	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/search"
	"thynote/internal/store"
	"thynote/internal/tasks"
	"thynote/internal/telemetry"
)

//go:embed testdata/*.json
var data embed.FS

type Result struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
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

func (s Summary) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d/%d passed\n", s.Suite, s.Passed(), len(s.Results))
	for _, r := range s.Results {
		mark := "✓"
		if !r.Passed {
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

// ── Agent ────────────────────────────────────────────────────────────────

type agentCase struct {
	Name  string `json:"name"`
	Notes []struct {
		Title   string `json:"title"`
		Content string `json:"content"`
	} `json:"notes"`
	Prompt          string   `json:"prompt"`
	Approve         string   `json:"approve"` // decision for any approval; default "once"
	ExpectTools     []string `json:"expectTools"`
	ForbidTools     []string `json:"forbidTools"`
	ExpectApproval  bool     `json:"expectApproval"`
	ReplyContains   []string `json:"replyContains"`
	ExpectNotesLeft *int     `json:"expectNotesLeft"`
}

// TraceTo, when set, receives the full decision log of every failed agent
// case (thynote eval --trace).
var TraceTo io.Writer

// Agent runs every agent case against a provider/model.
func Agent(ctx context.Context, p llm.Provider, model string) (Summary, error) {
	cases, err := load[agentCase]("agent.json")
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{Suite: fmt.Sprintf("agent (%s/%s)", p.Profile().ID, model)}
	for _, c := range cases {
		res, err := runAgentCase(ctx, p, model, c)
		if err != nil {
			res = Result{Name: c.Name, Detail: err.Error()}
		}
		sum.Results = append(sum.Results, res)
	}
	return sum, nil
}

func runAgentCase(ctx context.Context, p llm.Provider, model string, c agentCase) (Result, error) {
	db, cleanup, err := tempDB()
	if err != nil {
		return Result{}, err
	}
	defer cleanup()

	noteSvc := notes.NewService(db)
	for _, n := range c.Notes {
		if _, err := noteSvc.CreateFromText(ctx, n.Title, n.Content, ""); err != nil {
			return Result{}, err
		}
	}
	searchSvc := search.NewService(db, nil, func() search.Embedding { return search.Embedding{} })
	tools := agent.Toolset(agent.Deps{
		Notes: noteSvc, Search: searchSvc, Tasks: tasks.NewService(db, true),
		Schedule: schedule.NewService(db), Reports: telemetry.NewReporter(db),
	})
	decision := agent.Decision(c.Approve)
	if decision == "" {
		decision = agent.AllowOnce
	}
	asked := false
	approver := agent.ApproverFunc(func(context.Context, agent.ApprovalRequest) (agent.Decision, error) {
		asked = true
		return decision, nil
	})
	runner := agent.NewRunner(tools, nil, approver, nil)
	out := runner.Run(ctx, agent.Request{Provider: p, Model: model, Prompt: c.Prompt, Limits: agent.DefaultLimits()})

	called := calledTools(out.Trace)
	var problems []string
	if out.Status != agent.StatusDone {
		problems = append(problems, fmt.Sprintf("status %s (%s)", out.Status, out.Hint))
	}
	for _, t := range c.ExpectTools {
		if !slices.Contains(called, t) {
			problems = append(problems, "did not call "+t)
		}
	}
	for _, t := range c.ForbidTools {
		if slices.Contains(called, t) {
			problems = append(problems, "called forbidden "+t)
		}
	}
	if c.ExpectApproval && !asked {
		problems = append(problems, "approval gate never fired")
	}
	for _, s := range c.ReplyContains {
		if !strings.Contains(strings.ToLower(out.Reply), strings.ToLower(s)) {
			problems = append(problems, fmt.Sprintf("reply lacks %q", s))
		}
	}
	if c.ExpectNotesLeft != nil {
		left, _ := noteSvc.Recent(ctx, 100)
		if len(left) != *c.ExpectNotesLeft {
			problems = append(problems, fmt.Sprintf("%d notes left, want %d", len(left), *c.ExpectNotesLeft))
		}
	}
	if len(problems) > 0 && TraceTo != nil {
		fmt.Fprintf(TraceTo, "── trace: %s\n", c.Name)
		for _, e := range out.Trace {
			fmt.Fprintf(TraceTo, "  [%s] %s\n", e.Kind, e.Data)
		}
	}
	if len(problems) > 0 { // show what the model did, so a failure explains itself
		reply := strings.Join(strings.Fields(out.Reply), " ")
		if len(reply) > 240 {
			reply = reply[:240] + "…"
		}
		problems = append(problems, fmt.Sprintf("\n      tools: %v\n      reply: %q", called, reply))
	}
	return Result{Name: c.Name, Passed: len(problems) == 0, Detail: strings.Join(problems, "; ")}, nil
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
