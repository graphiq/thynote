package agent

import (
	"context"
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
