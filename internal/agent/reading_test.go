package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"thynote/internal/llm"
)

// longJournal is ~30 KB of dated days with one fact on day 200.
func longJournal() string {
	var b strings.Builder
	for i := 1; b.Len() < 30000; i++ {
		fmt.Fprintf(&b, "Day %d. Worked on the compiler project, reviewed parsing notes, went for a run and cooked dinner.\n\n", i)
		if i == 200 {
			b.WriteString("Day 200 again. The dentist appointment is on Friday at 4:30 pm at the clinic on Rue Lumumba.\n\n")
		}
	}
	return b.String()
}

// The note was cut at 6,000 characters with no way to read the rest. Now it
// comes in parts, says so, and can be read around words.
func TestReadNoteLongNoteInParts(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := withBudget(context.Background(), 6000)
	n, _ := ns.CreateFromText(ctx, "Journal", longJournal(), "")
	read := func(js string) string {
		t.Helper()
		res, err := readNote(d).Run(ctx, json.RawMessage(js))
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Output) > 6000 {
			t.Fatalf("%d characters, over the budget", len(res.Output))
		}
		return res.Output
	}

	first := read(`{"id":"` + n.ID + `"}`)
	for _, want := range []string{"too long to read at once", "This is part 1 of", "Next: read_note with part=2", "Outline (part: where):", "1: Day 1."} {
		if !strings.Contains(first, want) {
			t.Errorf("part 1 lacks %q:\n%s", want, first[:400])
		}
	}
	if strings.Contains(first, "4:30") {
		t.Fatal("the fact is deep in the note, not in part 1")
	}

	found := read(`{"id":"` + n.ID + `","find":"dentist appointment"}`)
	if !strings.Contains(found, "4:30 pm at the clinic on Rue Lumumba") || !strings.Contains(found, `Found “dentist appointment” under “Day 200`) {
		t.Fatalf("find:\n%s", found[:600])
	}

	second := read(`{"id":"` + n.ID + `","part":2}`)
	if !strings.Contains(second, "This is part 2 of") || !strings.Contains(second, "[…earlier text not shown…]") {
		t.Fatalf("part 2:\n%s", second[:300])
	}
	if miss := read(`{"id":"` + n.ID + `","find":"helicopter"}`); !strings.Contains(miss, "None of the words in “helicopter” are in this note") {
		t.Fatal(miss[:300])
	}

	// A smaller model gets smaller parts, still within its budget.
	small := withBudget(context.Background(), 3500)
	res, _ := readNote(d).Run(small, json.RawMessage(`{"id":"`+n.ID+`","find":"dentist"}`))
	if len(res.Output) > 3500 || !strings.Contains(res.Output, "4:30") {
		t.Fatalf("%d chars", len(res.Output))
	}

	// A short note still comes whole, as before.
	s, _ := ns.CreateFromText(ctx, "Short", "Just one line.", "")
	if out := read(`{"id":"` + s.ID + `"}`); strings.Contains(out, "part") || !strings.Contains(out, "Just one line.") {
		t.Fatal(out)
	}
}

// Search showed one spot per note, and in a long note not always the right
// one. Now it shows each place that matches, with where it is.
func TestSearchShowsEveryPlaceThatMatches(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	ns.CreateFromText(ctx, "Trip", strings.Repeat("Filler about the weather and trains. ", 60)+"\n\nPassport is in the blue drawer.\n\n"+
		strings.Repeat("More filler about museums and food. ", 60)+"\n\nThe spare passport photos are in the red folder.", "")
	ns.CreateFromText(ctx, "Journal", longJournal(), "")

	res, _ := searchNotes(d).Run(ctx, json.RawMessage(`{"query":"passport"}`))
	if !strings.Contains(res.Output, "blue drawer") || !strings.Contains(res.Output, "red folder") {
		t.Fatalf("both places:\n%s", res.Output)
	}
	res, _ = searchNotes(d).Run(ctx, json.RawMessage(`{"query":"dentist appointment"}`))
	if !strings.Contains(res.Output, "4:30") || !strings.Contains(res.Output, "under “Day 200") || !strings.Contains(res.Output, "length=") {
		t.Fatalf("buried fact:\n%s", res.Output)
	}
}

// The runner hands tools the budget; nothing reaches the model cut off
// mid-text with no way to get the rest.
func TestRunnerPassesBudgetToTools(t *testing.T) {
	d, ns, _ := fullDeps(t)
	ctx := context.Background()
	n, _ := ns.CreateFromText(ctx, "Journal", longJournal(), "")
	p := &scripted{locality: llm.Local, replies: []llm.Message{
		{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "1", Name: "read_note", Args: json.RawMessage(`{"id":"` + n.ID + `"}`)}}},
		{Role: llm.RoleAssistant, Content: "done"},
	}}
	lim := DefaultLimits()
	lim.MaxToolOutput = 4000
	NewRunner(Toolset(d), nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(ctx, Request{Provider: p, Model: "m", Prompt: "read it", Limits: lim})
	last := p.seen[len(p.seen)-1]
	got := last[len(last)-1].Content
	if len(got) > 4000 || strings.Contains(got, "(truncated,") || !strings.Contains(got, "part=2") {
		t.Fatalf("%d chars: …%s", len(got), got[max(0, len(got)-200):])
	}
}

func TestGiveUpWithoutLookingIsNudged(t *testing.T) {
	missing := []string{
		"I don't have information about your dentist appointment or location. Please check your calendar or notes for this information.",
		"I couldn't find anything about that.",
		"I don't know when your appointment is.",
		"There's no information about a passport in what I have.",
		"I don't have access to the wifi password at the cabin.",
		"I can't directly unmark tasks without seeing the specific task details. Could you provide more information about the task?",
	}
	for _, r := range missing {
		if nudgeFor(r, false) == "" {
			t.Errorf("not nudged without looking: %q", r)
		}
		if nudgeFor(r, true) != "" {
			t.Errorf("nudged after looking: %q", r)
		}
	}
	// Announcing an action instead of taking it is sent back either way.
	for _, promise := range []string{
		"I'll mark the task as done. Let me know if there's anything else.",
		"I'll mark the task as done. Let me know if you'd like to add any additional details.",
	} {
		if nudgeFor(promise, false) == "" || nudgeFor(promise, true) == "" {
			t.Errorf("a promised action wasn't nudged: %q", promise)
		}
	}
	for _, r := range []string{
		"The capital of Japan is Tokyo.",
		"I can't set alarms, but I can add a task with a due time.",
		"Newton's second law says force equals mass times acceleration.",
		"I don't have access to real-time weather information.",
		"I'll add it to your tasks if you want.",
		"Would you like me to create a note for this?",
	} {
		if nudgeFor(r, false) != "" {
			t.Errorf("nudged a fine answer: %q", r)
		}
	}
}

// A give-up that will be sent back never shows; anything else streams
// whole and in order once its opening has been checked.
func TestStreamerHoldsBackAGiveUp(t *testing.T) {
	feed := func(hold bool, reply string) string {
		var shown strings.Builder
		f := streamer(func(s string) { shown.WriteString(s) }, hold)
		for _, w := range strings.SplitAfter(reply, " ") { // word by word, like a stream
			f(w)
		}
		return shown.String()
	}
	giveUp := "I don't have any information about your dentist appointment. You might want to check your calendar, or ask the clinic directly for the time and the address."
	if got := feed(true, giveUp); got != "" {
		t.Fatalf("give-up was shown: %q", got)
	}
	fine := "Newton's second law says that the force on an object equals its mass times its acceleration, F = ma. Double the force and the acceleration doubles too, for the same mass."
	if got := feed(true, fine); got != fine {
		t.Fatalf("lost or reordered text: %q", got)
	}
	// After a tool ran, nothing is held back.
	if got := feed(false, giveUp); got != giveUp {
		t.Fatal("held back after looking")
	}
}
