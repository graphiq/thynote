package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"thynote/internal/llm"
)

func TestCalm(t *testing.T) {
	cases := []struct{ in, source, want string }{
		{"I'm here! Ask away!", "", "I'm here. Ask away."},
		{"Done!!!\n\nThe list is ready!", "", "Done.\n\nThe list is ready."},
		{"Really?! That's new.", "", "Really? That's new."},
		{"**Saved!** It's in School.", "", "**Saved.** It's in School."},
		// Not the assistant's own excitement.
		{"Use `a != b!` here.", "", "Use `a != b!` here."},
		{"```\nprint('hi!')\n```", "", "```\nprint('hi!')\n```"},
		{`The note says "call me!" today.`, "", `The note says "call me!" today.`},
		{"It says “happy birthday!” at the top.", "", "It says “happy birthday!” at the top."},
		{"![cat.png](attachment)", "", "![cat.png](attachment)"},
		{"Your note Party time! is in Personal.", `title="Party time!"`, "Your note Party time! is in Personal."},
	}
	for _, c := range cases {
		if got := calm(c.in, c.source); got != c.want {
			t.Errorf("calm(%q)\n got  %q\n want %q", c.in, got, c.want)
		}
	}
}

func TestCannedReply(t *testing.T) {
	noon := time.Date(2026, 11, 18, 12, 0, 0, 0, time.Local)
	for _, p := range []string{"yo", "Hi!", "hey decim", "  hello. ", "good morning", "who are you?", "What’s your name", "thanks!", "thank you so much", "how are you"} {
		if line, ok := cannedReply(p, noon); !ok || line == "" || strings.Contains(line, "!") {
			t.Errorf("%q: %q %v", p, line, ok)
		}
	}
	for _, p := range []string{"hi, what's due tomorrow?", "who are you meeting on friday", "thanks for the list, now add milk", "hello world in python", "what are you able to do with my notes"} {
		if line, ok := cannedReply(p, noon); ok {
			t.Errorf("%q is a real request, got %q", p, line)
		}
	}
	late := time.Date(2026, 11, 18, 2, 0, 0, 0, time.Local)
	if line, _ := cannedReply("yo", late); !strings.Contains(line, "Late") && !strings.Contains(line, "Still here") {
		t.Errorf("at 2 AM: %q", line)
	}
}

func runOnce(p *scripted, prompt string) Outcome {
	return NewRunner(nil, nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(context.Background(), Request{Provider: p, Model: "m", Prompt: prompt, Limits: DefaultLimits()})
}

// Small talk is answered without calling the model.
func TestSmallTalkSkipsTheModel(t *testing.T) {
	p := &scripted{locality: llm.Local}
	out := runOnce(p, "yo")
	if p.calls != 0 || out.Reply == "" || out.Status != StatusDone {
		t.Fatalf("%d calls, %+v", p.calls, out)
	}
}

// An empty reply is retried once, and never reaches the user blank.
func TestEmptyReplyIsRetriedThenExplained(t *testing.T) {
	p := &scripted{locality: llm.Local, replies: []llm.Message{
		{Role: llm.RoleAssistant},
		{Role: llm.RoleAssistant, Content: "Tuesday at 10."},
	}}
	if out := runOnce(p, "when is the exam?"); p.calls != 2 || out.Reply != "Tuesday at 10." {
		t.Fatalf("%d calls, reply %q", p.calls, out.Reply)
	}
	p = &scripted{locality: llm.Local, replies: []llm.Message{{Role: llm.RoleAssistant}, {Role: llm.RoleAssistant}}}
	if out := runOnce(p, "when is the exam?"); p.calls != 2 || out.Reply != noAnswer {
		t.Fatalf("%d calls, reply %q", p.calls, out.Reply)
	}
}

func TestChirpyOpenerIsCalmed(t *testing.T) {
	p := &scripted{locality: llm.Local, replies: []llm.Message{{Role: llm.RoleAssistant, Content: "Paris is the capital of France! What can I assist you with?"}}}
	if out := runOnce(p, "capital of France?"); out.Reply != "Paris is the capital of France." {
		t.Fatalf("%q", out.Reply)
	}
}

func TestClaimsNoteWrite(t *testing.T) {
	for _, r := range []string{
		`All your tasks have been added to your note "write something" and are due today.`,
		"I put the steps in the note.",
		"Saved into this note.",
	} {
		if !claimsNoteWrite(r) {
			t.Errorf("missed: %q", r)
		}
	}
	for _, r := range []string{
		"The tasks are on the Tasks page. The note wasn't changed.",
		"I added three tasks from your note to the Tasks page.",
		"They were not added to your note.",
		"Your note says to add eggs.",
	} {
		if claimsNoteWrite(r) {
			t.Errorf("false alarm: %q", r)
		}
	}
}

// Tasks on the Tasks page can't be reported as written in the note.
func TestReplyCannotClaimANoteItDidNotChange(t *testing.T) {
	added := Tool{Name: "add_task", Effect: Write, Params: `{"type":"object","properties":{}}`,
		Run: func(context.Context, json.RawMessage) (Result, error) { return Result{Output: "Added"}, nil }}
	wrong := llm.Message{Role: llm.RoleAssistant, Content: "All your tasks have been added to your note."}
	run := func(replies ...llm.Message) Outcome {
		p := &scripted{locality: llm.Cloud, replies: append([]llm.Message{call("add_task")}, replies...)}
		return NewRunner([]Tool{added}, nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
			Run(context.Background(), Request{Provider: p, Model: "m", Prompt: "plan dinner", Limits: DefaultLimits()})
	}
	if out := run(wrong, llm.Message{Role: llm.RoleAssistant, Content: "They're on the Tasks page."}); out.Reply != "They're on the Tasks page." {
		t.Fatalf("corrected: %q", out.Reply)
	}
	if out := run(wrong, wrong); !strings.Contains(out.Reply, "The note wasn't changed") {
		t.Fatalf("still wrong, and unmarked: %q", out.Reply)
	}
}

func TestRequestsForTheNote(t *testing.T) {
	for _, r := range []string{"add the steps to this note as tasks", "put a checklist in my note", "write them into the open note"} {
		if !asksForNote(r) {
			t.Errorf("missed: %q", r)
		}
	}
	for _, r := range []string{"Find my note about heaps and add a task to review it by Friday.", "add a task to buy milk", "add a task to review this note tomorrow"} {
		if asksForNote(r) {
			t.Errorf("false alarm: %q", r)
		}
	}
	history := []llm.Message{{Role: llm.RoleUser, Content: "put the steps in this note"}, {Role: llm.RoleAssistant, Content: "Should I go ahead?"}}
	if got := requestOf("yes", history); got != "put the steps in this note" {
		t.Fatalf("a bare yes: %q", got)
	}
	if got := requestOf("add milk", history); got != "add milk" {
		t.Fatalf("a new request: %q", got)
	}
}
