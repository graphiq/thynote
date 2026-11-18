package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"thynote/internal/llm"
)

func prefetchRun(t *testing.T, where llm.Locality, question string) (*scripted, Outcome) {
	t.Helper()
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Journal", longJournal(), "")
	ns.CreateFromText(ctx, "Groceries", "eggs, rice, lemons", "")
	p := &scripted{locality: where, replies: []llm.Message{{Role: llm.RoleAssistant, Content: "ok"}}}
	out := NewRunner(Toolset(d), nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(ctx, Request{Provider: p, Model: "m", Prompt: question, Limits: DefaultLimits()})
	return p, out
}

// sentSearch returns the search result the model saw before its first answer.
func sentSearch(p *scripted) string {
	if len(p.seen) == 0 {
		return "" // answered without calling the model at all
	}
	for _, m := range p.seen[0] {
		if m.Role == llm.RoleTool && m.ToolName == "search_notes" {
			return m.Content
		}
	}
	return ""
}

func TestPrefetchWhenANoteClearlyMatches(t *testing.T) {
	p, out := prefetchRun(t, llm.Local, "when is my dentist appointment and where please")
	got := sentSearch(p)
	if !strings.Contains(got, "4:30") {
		t.Fatalf("not prefetched: %q", got)
	}
	if p.calls != 1 || len(out.Refs) == 0 {
		t.Fatalf("%d model calls, refs %v", p.calls, out.Refs)
	}
	// It shows in the decision log like any search.
	if !strings.Contains(strings.Join(calledInTrace(out), ","), "search_notes") {
		t.Fatal("not in the trace")
	}
}

func TestNoPrefetchForGeneralQuestions(t *testing.T) {
	for _, q := range []string{"What's the capital of Japan?", "hi", "thanks!", "explain how a heap works"} {
		if p, _ := prefetchRun(t, llm.Local, q); sentSearch(p) != "" {
			t.Errorf("prefetched for %q", q)
		}
	}
}

func TestNoPrefetchForCloudModels(t *testing.T) {
	// Note text leaves the device only with approval: never fetched up front.
	if p, _ := prefetchRun(t, llm.Cloud, "when is my dentist appointment and where"); sentSearch(p) != "" {
		t.Fatal("prefetched for a cloud model")
	}
}

func calledInTrace(out Outcome) []string {
	var names []string
	for _, e := range out.Trace {
		if e.Kind == EvToolResult {
			names = append(names, string(e.Data))
		}
	}
	return names
}

// "Give me a quick summary of what I wrote today" is about a time, not about
// the words "quick" or "summary": it lists everything edited today.
func TestTimeQuestionWithFillerListsTheTime(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Standup notes", "shipped the find bar", "")
	ns.CreateFromText(ctx, "Lab 4", "Measured the pendulum period: 2.01 s.", "")
	for _, q := range []string{"Give me a quick summary of what I wrote today.", "can you summarise my notes from today please"} {
		res, err := searchNotes(d).Run(ctx, []byte(`{"query":"`+q+`"}`))
		if err != nil || !strings.Contains(res.Output, "find bar") || !strings.Contains(res.Output, "pendulum") {
			t.Fatalf("%q: %v\n%s", q, err, res.Output)
		}
	}
}

// "What tasks are due soon?" is list_tasks' question. Notes that mention
// tasks and due dates must not be offered as the answer first.
func TestNoPrefetchForAnotherToolsQuestion(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Roadmap", "Ship the task view soon. Essay due 3 December. Release due early next year.", "")
	ns.CreateFromText(ctx, "Dentist", "The dentist appointment is on Friday at 4:30 pm.", "")
	ask := func(q string) string {
		p := &scripted{locality: llm.Local, replies: []llm.Message{{Role: llm.RoleAssistant, Content: "ok"}}}
		NewRunner(Toolset(d), nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
			Run(ctx, Request{Provider: p, Model: "m", Prompt: q, Limits: DefaultLimits()})
		return sentSearch(p)
	}
	for _, q := range []string{"What tasks are due soon?", "anything overdue?", "what's on my calendar tomorrow", "which folders do I have"} {
		if got := ask(q); got != "" {
			t.Errorf("prefetched notes for %q:\n%s", q, got)
		}
	}
	if got := ask("when is my dentist appointment"); !strings.Contains(got, "4:30") {
		t.Fatalf("a question about notes should still prefetch: %q", got)
	}
}

// A lone common word, or a time word with words no note matches, isn't a
// question about notes: nothing is fetched for it.
func TestNoPrefetchForWeakMatches(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	for i := 0; i < 8; i++ {
		ns.CreateFromText(ctx, fmt.Sprintf("Log %d", i), "Still tired, still behind on the reading. The article on compilers was good.", "")
	}
	ns.CreateFromText(ctx, "Dentist", "The dentist appointment is on Friday at 4:30 pm.", "")
	ask := func(q string) string {
		p := &scripted{locality: llm.Local, replies: []llm.Message{{Role: llm.RoleAssistant, Content: "ok"}}}
		NewRunner(Toolset(d), nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
			Run(ctx, Request{Provider: p, Model: "m", Prompt: q, Limits: DefaultLimits()})
		return sentSearch(p)
	}
	for _, q := range []string{
		"What do I still have to do?",                                     // "still" is in every log
		"Summarise the article at https://example.com/news/today for me.", // "today" + words no note matches
		"Book me a table for two at a restaurant tonight.",
	} {
		if got := ask(q); got != "" {
			t.Errorf("prefetched for %q:\n%s", q, got)
		}
	}
	if got := ask("dentist"); !strings.Contains(got, "4:30") {
		t.Fatalf("a rare lone word should still prefetch: %q", got)
	}
}

// Questions about the trash belong to restore_note: notes that happen to
// share a word with them ("right now") must not be offered as the trash.
func TestNoPrefetchForTrashQuestions(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Journal", "Right now I'm reading, and right now it's raining.", "")
	p := &scripted{locality: llm.Local, replies: []llm.Message{{Role: llm.RoleAssistant, Content: "ok"}}}
	NewRunner(Toolset(d), nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(ctx, Request{Provider: p, Model: "m", Prompt: "what's in my trash right now?", Limits: DefaultLimits()})
	if got := sentSearch(p); got != "" {
		t.Fatalf("prefetched notes for a trash question:\n%s", got)
	}
}
