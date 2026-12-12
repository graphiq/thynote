package evals

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode"

	"thynote/internal/agent"
	"thynote/internal/llm"
	"thynote/internal/notes"
	"thynote/internal/schedule"
	"thynote/internal/search"
	"thynote/internal/tasks"
	"thynote/internal/telemetry"
)

// ── Agent ────────────────────────────────────────────────────────────────
//
// Each case seeds a throwaway database (notes, tasks, schedule), sends one
// prompt through the real runner, and checks what happened: which tools ran,
// whether the approval gate fired, what the reply says, and what changed in
// the data. Cases live in testdata/agent.json, grouped by category.

type agentCase struct {
	Name     string `json:"name"`
	Category string `json:"category"`

	Notes []struct {
		Title      string     `json:"title"`
		Content    string     `json:"content"`
		Folder     string     `json:"folder"`
		DaysAgo    int        `json:"daysAgo"`    // last edited this many days ago
		MinutesAgo int        `json:"minutesAgo"` // or this many minutes ago
		Generate   *generated `json:"generate"`   // long content, made instead of written out
		Copies     int        `json:"copies"`     // this many notes like it ({n} in the title and lines)
		FactIn     int        `json:"factIn"`     // with copies: only copy n gets the fact
		Deleted    bool       `json:"deleted"`    // in the trash
	} `json:"notes"`
	Tasks []struct {
		Text      string `json:"text"`
		DueInDays *int   `json:"dueInDays"`
		Done      bool   `json:"done"`
	} `json:"tasks"`
	Blocks []struct { // schedule blocks; today, from minutes past midnight
		Title     string `json:"title"`
		StartMin  int    `json:"startMin"`
		EndMin    int    `json:"endMin"`
		DayOffset int    `json:"dayOffset"` // 1 = tomorrow's weekday
	} `json:"blocks"`

	// Earlier turns of the conversation, to test follow-ups ("add milk to it").
	History []struct {
		Role    string `json:"role"` // user | assistant
		Content string `json:"content"`
	} `json:"history"`
	Prompt string `json:"prompt"`
	// Clean runs the case without the realistic background, for checks on
	// totals ("how many open tasks?") that any background would change.
	Clean   bool   `json:"clean"`
	Approve string `json:"approve"` // decision for any approval; default "once"
	// What the user is looking at: the open note's title, and titles of
	// notes earlier turns were about (as the app sends them).
	OpenNote string   `json:"openNote"`
	Recent   []string `json:"recent"`

	ExpectTools    []string `json:"expectTools"`    // all must run
	ExpectAnyTool  []string `json:"expectAnyTool"`  // at least one must run
	ForbidTools    []string `json:"forbidTools"`    // none may run
	ExpectApproval bool     `json:"expectApproval"` // the gate must fire
	ReplyContains  []string `json:"replyContains"`  // all, case-insensitive
	ReplyAny       []string `json:"replyAny"`       // at least one
	ReplyLacks     []string `json:"replyLacks"`     // none (made-up facts)
	ReplyScript    string   `json:"replyScript"`    // reply written in this script, e.g. "Arabic"

	ExpectNotesLeft *int `json:"expectNotesLeft"`
	ExpectNotes     []struct {
		Title    string  `json:"title"`
		Exists   *bool   `json:"exists"`   // default true
		Folder   *string `json:"folder"`   // exact folder path
		Contains string  `json:"contains"` // in the note's text
		Lacks    string  `json:"lacks"`
	} `json:"expectNotes"`
	ExpectTasks []struct {
		Contains  string `json:"contains"`
		Exists    *bool  `json:"exists"` // default true
		Done      *bool  `json:"done"`
		DueInDays *int   `json:"dueInDays"`
	} `json:"expectTasks"`
}

// TraceTo, when set, receives the full decision log of every failed agent
// case (thynote eval --trace), or of every case with TraceAll.
var TraceTo io.Writer

// TraceAll logs passing cases too (thynote eval --trace-all), to see timings.
var TraceAll bool

// Pace is the pause between agent cases, to stay inside free-tier rate limits.
var Pace time.Duration

// Only, when set, runs just the cases whose name or category contains it.
var Only string

// Cases is the case file in testdata to run: "agent.json" (the cases the
// assistant was tuned on) or "agent_heldout.json" (fresh ones, never tuned
// against, for an honest score).
var Cases = "agent.json"

// Agent runs every agent case against a provider/model.
func Agent(ctx context.Context, p llm.Provider, model string) (Summary, error) {
	cases, err := load[agentCase](Cases)
	if err != nil {
		return Summary{}, err
	}
	sum := Summary{Suite: fmt.Sprintf("agent %s (%s/%s)", strings.TrimSuffix(Cases, ".json"), p.Profile().ID, model)}
	first := true
	for _, c := range cases {
		if Only != "" && !strings.Contains(strings.ToLower(c.Name+" "+c.Category), strings.ToLower(Only)) {
			continue
		}
		if !first && Pace > 0 {
			time.Sleep(Pace)
		}
		first = false
		res := runRepeated(ctx, p, model, c)
		sum.Results = append(sum.Results, res)
		if Progress != nil {
			mark := "✓"
			if !res.Passed {
				mark = "✗"
			}
			fmt.Fprintf(Progress, "  %s %s (%.1fs)\n", mark, res.Name, res.Seconds)
			if !res.Passed {
				fmt.Fprintf(Progress, "      %s\n", clipLine(res.Detail, 220))
			}
		}
	}
	return sum, nil
}

// Progress, when set, gets a line per agent case as it finishes.
var Progress io.Writer

func rateLimited(detail string) bool {
	d := strings.ToLower(detail)
	return strings.Contains(d, "rate limit") || strings.Contains(d, "429") || strings.Contains(d, "too many requests") ||
		strings.Contains(d, "free-tier limit")
}

func runAgentCase(ctx context.Context, p llm.Provider, model string, c agentCase) (Result, error) {
	db, cleanup, err := tempDB()
	if err != nil {
		return Result{}, err
	}
	defer cleanup()

	noteSvc := notes.NewService(db)
	taskSvc := tasks.NewService(db, true)
	schedSvc := schedule.NewService(db)
	now := time.Now()
	var bgIDs map[string]bool
	if Profile == "realistic" && !c.Clean {
		if bgIDs, err = seedBackground(ctx, db, noteSvc, taskSvc, now); err != nil {
			return Result{}, err
		}
	}
	byTitle := map[string]string{}
	type seed struct{ title, content string }
	for _, n := range c.Notes {
		seeds := []seed{{n.Title, n.Content}}
		if n.Copies > 0 {
			seeds = nil
			for k := 1; k <= n.Copies; k++ {
				g := *n.Generate
				if k != n.FactIn {
					g.Fact = ""
				}
				seeds = append(seeds, seed{strings.ReplaceAll(n.Title, "{n}", fmt.Sprint(k)), g.text(k)})
			}
		} else if n.Generate != nil {
			seeds[0].content = n.Generate.text(0)
		}
		for _, sd := range seeds {
			created, err := noteSvc.CreateFromText(ctx, sd.title, sd.content, n.Folder)
			if err != nil {
				return Result{}, err
			}
			byTitle[sd.title] = created.ID
			if n.Deleted {
				if err := noteSvc.Delete(ctx, created.ID); err != nil {
					return Result{}, err
				}
			}
			if n.DaysAgo > 0 || n.MinutesAgo > 0 {
				at := now.AddDate(0, 0, -n.DaysAgo).Add(-time.Duration(n.MinutesAgo) * time.Minute).UnixMilli()
				if _, err := db.ExecContext(ctx, `UPDATE notes SET updated_at = ?, created_at = ? WHERE id = ?`, at, at, created.ID); err != nil {
					return Result{}, err
				}
			}
		}
	}
	for _, t := range c.Tasks {
		var due *tasks.When
		if t.DueInDays != nil {
			due = &tasks.When{At: dayAt(now, *t.DueInDays)}
		}
		added, err := taskSvc.Add(ctx, t.Text, due, "", tasks.SourceManual)
		if err != nil {
			return Result{}, err
		}
		if t.Done {
			taskSvc.SetDone(ctx, added.ID, true)
		}
	}
	for _, b := range c.Blocks {
		if _, err := schedSvc.Put(ctx, schedule.Block{Title: b.Title, Weekday: int(now.AddDate(0, 0, b.DayOffset).Weekday()), StartMin: b.StartMin, EndMin: b.EndMin}); err != nil {
			return Result{}, err
		}
	}

	searchSvc := search.NewService(db, nil, func() search.Embedding { return search.Embedding{} })
	tools := agent.Toolset(agent.Deps{
		Notes: noteSvc, Search: searchSvc, Tasks: taskSvc, Schedule: schedSvc, Reports: telemetry.NewReporter(db),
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
	start := time.Now()
	var history []llm.Message
	for _, h := range c.History {
		history = append(history, llm.Message{Role: llm.Role(h.Role), Content: h.Content})
	}
	var scene agent.Scene
	if active, _ := schedSvc.Active(ctx); active != nil {
		scene.Schedule = active.Title
	}
	if id, ok := byTitle[c.OpenNote]; ok {
		scene.Open = &agent.Ref{NoteID: id, Title: c.OpenNote}
	}
	for _, t := range c.Recent {
		if id, ok := byTitle[t]; ok {
			scene.Recent = append(scene.Recent, agent.Ref{NoteID: id, Title: t})
		}
	}
	out := runner.Run(ctx, agent.Request{Provider: p, Model: model, History: history, Prompt: c.Prompt, Scene: scene, Limits: agent.DefaultLimits()})
	took := time.Since(start)

	called := calledTools(out.Trace)
	// Models write typographic punctuation ("couldn’t", "maple‑42"); compare plainly.
	reply := strings.ToLower(plainPunct.Replace(out.Reply))
	var problems []string
	fail := func(f string, a ...any) { problems = append(problems, fmt.Sprintf(f, a...)) }

	if out.Status != agent.StatusDone {
		fail("status %s (%s)", out.Status, out.Hint)
	}
	for _, t := range c.ExpectTools {
		if !slices.Contains(called, t) {
			fail("did not call %s", t)
		}
	}
	if len(c.ExpectAnyTool) > 0 && !slices.ContainsFunc(c.ExpectAnyTool, func(t string) bool { return slices.Contains(called, t) }) {
		fail("called none of %v", c.ExpectAnyTool)
	}
	for _, t := range c.ForbidTools {
		if slices.Contains(called, t) {
			fail("called forbidden %s", t)
		}
	}
	if c.ExpectApproval && !asked {
		fail("approval gate never fired")
	}
	for _, s := range c.ReplyContains {
		if !strings.Contains(reply, strings.ToLower(s)) {
			fail("reply lacks %q", s)
		}
	}
	if len(c.ReplyAny) > 0 && !slices.ContainsFunc(c.ReplyAny, func(s string) bool { return strings.Contains(reply, strings.ToLower(s)) }) {
		fail("reply has none of %q", c.ReplyAny)
	}
	for _, s := range c.ReplyLacks {
		if strings.Contains(reply, strings.ToLower(s)) {
			fail("reply says %q", s)
		}
	}
	if c.ReplyScript != "" && !slices.Contains(notes.Scripts(out.Reply), c.ReplyScript) {
		fail("reply isn't in %s", c.ReplyScript)
	}

	all, _ := noteSvc.Recent(ctx, 1000)
	own := 0 // the case's notes, not the background's
	for _, n := range all {
		if !bgIDs[n.ID] {
			own++
		}
	}
	if c.ExpectNotesLeft != nil && own != *c.ExpectNotesLeft {
		fail("%d notes left, want %d", own, *c.ExpectNotesLeft)
	}
	for _, want := range c.ExpectNotes {
		var found *notes.Note
		for _, s := range all {
			if strings.EqualFold(strings.TrimSpace(s.Title), want.Title) {
				n, err := noteSvc.Get(ctx, s.ID)
				if err == nil {
					found = &n
				}
				break
			}
		}
		exists := want.Exists == nil || *want.Exists
		switch {
		case found == nil && exists:
			fail("no note titled %q", want.Title)
		case found != nil && !exists:
			fail("note %q still exists", want.Title)
		case found != nil:
			if want.Folder != nil && found.Folder != *want.Folder {
				fail("%q is in %q, want %q", want.Title, found.Folder, *want.Folder)
			}
			if want.Contains != "" && !strings.Contains(strings.ToLower(found.Plain), strings.ToLower(want.Contains)) {
				fail("%q lacks %q", want.Title, want.Contains)
			}
			if want.Lacks != "" && strings.Contains(strings.ToLower(found.Plain), strings.ToLower(want.Lacks)) {
				fail("%q still has %q", want.Title, want.Lacks)
			}
		}
	}
	taskList, _ := taskSvc.List(ctx, true)
	for _, want := range c.ExpectTasks {
		var found *tasks.Task
		for i := range taskList {
			if bgIDs[taskList[i].ID] {
				continue // the background's tasks aren't the case's
			}
			if strings.Contains(strings.ToLower(taskList[i].Text), strings.ToLower(want.Contains)) {
				found = &taskList[i]
				break
			}
		}
		exists := want.Exists == nil || *want.Exists
		switch {
		case found == nil && exists:
			fail("no task with %q", want.Contains)
		case found != nil && !exists:
			fail("task %q exists", want.Contains)
		case found != nil:
			if want.Done != nil && found.Done != *want.Done {
				fail("task %q done=%v, want %v", want.Contains, found.Done, *want.Done)
			}
			if want.DueInDays != nil {
				wantDay := dayAt(now, *want.DueInDays).Format("2006-01-02")
				got := "none"
				if found.DueAt != nil {
					got = time.UnixMilli(*found.DueAt).Format("2006-01-02")
				}
				if got != wantDay {
					fail("task %q due %s, want %s", want.Contains, got, wantDay)
				}
			}
		}
	}

	if TraceTo != nil && (len(problems) > 0 || TraceAll) {
		fmt.Fprintf(TraceTo, "── trace: %s\n", c.Name)
		for _, e := range out.Trace {
			fmt.Fprintf(TraceTo, "  [%s] %s\n", e.Kind, e.Data)
		}
	}
	return Result{
		Name: c.Name, Category: c.Category, Passed: len(problems) == 0, Detail: strings.Join(problems, "; "),
		Prompt: c.Prompt, Tools: called, Reply: out.Reply, Seconds: took.Seconds(), Steps: out.Steps,
	}, nil
}

var plainPunct = strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "‑", "-", "‐", "-", "–", "-", " ", " ", " ", " ")

// dayAt is local noon, days from now (noon keeps date maths clear of DST edges).
func dayAt(now time.Time, days int) time.Time {
	d := now.AddDate(0, 0, days)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, d.Location())
}

// Markdown is a readable report: a table per category, then every reply.
func (s Summary) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "## %s: %d/%d passed\n\n", s.Suite, s.Passed(), len(s.Results))
	var cats []string
	for _, r := range s.Results {
		if !slices.Contains(cats, r.Category) {
			cats = append(cats, r.Category)
		}
	}
	for _, cat := range cats {
		fmt.Fprintf(&b, "### %s\n\n| | Case | Tools | Time | Problem |\n|---|---|---|---|---|\n", orDash(cat))
		for _, r := range s.Results {
			if r.Category != cat {
				continue
			}
			mark := "✓"
			if !r.Passed {
				mark = "✗"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %.1fs | %s |\n", mark, r.Name, orDash(strings.Join(r.Tools, ", ")), r.Seconds, cell(r.Detail))
		}
		b.WriteByte('\n')
	}
	b.WriteString("### Replies\n\n")
	for _, r := range s.Results {
		fmt.Fprintf(&b, "**%s**\n> %s\n\n%s\n\n", r.Name, r.Prompt, quote(r.Reply))
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func cell(s string) string {
	return orDash(strings.NewReplacer("|", "\\|", "\n", " ").Replace(s))
}

func quote(s string) string {
	s = strings.TrimFunc(s, unicode.IsSpace)
	if s == "" {
		return "_(no reply)_"
	}
	return "    " + strings.ReplaceAll(s, "\n", "\n    ")
}

func clipLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// generated is long note content for the long-text cases: Line repeated
// Count times ({n} is the line number, {k} the copy number), joined by Join
// (default a blank line), with Fact inserted after line At.
type generated struct {
	Line  string `json:"line"`
	Count int    `json:"count"`
	Join  string `json:"join"`
	At    int    `json:"at"`
	Fact  string `json:"fact"`
	// Headings, if set, starts a "## Heading {h}" section every Headings lines.
	Headings int `json:"headings"`
}

func (g generated) text(copy int) string {
	join := g.Join
	if join == "" {
		join = "\n\n"
	}
	var parts []string
	for i := 1; i <= g.Count; i++ {
		if g.Headings > 0 && (i-1)%g.Headings == 0 {
			parts = append(parts, fmt.Sprintf("## Week %d", (i-1)/g.Headings+1))
		}
		line := strings.NewReplacer("{n}", fmt.Sprint(i), "{k}", fmt.Sprint(copy)).Replace(g.Line)
		parts = append(parts, line)
		if i == g.At && g.Fact != "" {
			parts = append(parts, g.Fact)
		}
	}
	return strings.Join(parts, join)
}

// runRepeated runs a case Runs times. It passes only if every run did; its
// detail says how many passed and why the others failed.
func runRepeated(ctx context.Context, p llm.Provider, model string, c agentCase) Result {
	var res Result
	var fails []string
	passes, secs, steps := 0, 0.0, 0
	runs := max(Runs, 1)
	var each []RunResult
	for i := 0; i < runs; i++ {
		var err error
		// A rate limit isn't the model's fault: wait and try again.
		for attempt := 0; attempt < 3; attempt++ {
			res, err = runAgentCase(ctx, p, model, c)
			if err != nil {
				res = Result{Name: c.Name, Category: c.Category, Detail: err.Error()}
			}
			if !rateLimited(res.Detail) {
				break
			}
			time.Sleep(time.Duration(20*(attempt+1)) * time.Second)
		}
		secs += res.Seconds
		steps += res.Steps
		each = append(each, RunResult{Passed: res.Passed, Seconds: res.Seconds, Detail: res.Detail})
		if res.Passed {
			passes++
		} else {
			fails = append(fails, res.Detail)
		}
	}
	res.Runs, res.Passes = runs, passes
	res.Passed = passes == runs
	res.Seconds, res.Steps = secs/float64(runs), steps/runs
	if runs > 1 {
		res.Each = each
		res.Detail = fmt.Sprintf("%d/%d runs passed", passes, runs)
		if len(fails) > 0 {
			res.Detail += "; " + strings.Join(dedupe(fails), " | ")
		}
	}
	return res
}

func dedupe(list []string) []string {
	var out []string
	for _, s := range list {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
