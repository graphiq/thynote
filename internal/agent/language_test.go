package agent

import (
	"context"
	"strings"
	"testing"

	"thynote/internal/llm"
)

func TestLanguageHint(t *testing.T) {
	ar := withUserScript(context.Background(), "Arabic")
	if h := languageHint(ar, []string{"Latin"}); !strings.Contains(h, "answer in Arabic") {
		t.Fatalf("%q", h)
	}
	if h := languageHint(ar, []string{"Latin", "Arabic"}); h != "" {
		t.Fatal("a note in the user's script needs no hint")
	}
	if h := languageHint(withUserScript(context.Background(), "Latin"), []string{"Cyrillic"}); h != "" {
		t.Fatal("Latin questions get no hint (scripts can't tell English from French)")
	}
}

func TestWrongLanguage(t *testing.T) {
	ask := "ماذا كتبت في ملاحظاتي عن قانون نيوتن الثاني؟"
	if s, wrong := wrongLanguage(ask, "Newton's second law: force equals mass times acceleration (F = ma)."); !wrong || s != "Arabic" {
		t.Fatal("English reply to an Arabic question not caught")
	}
	if _, wrong := wrongLanguage(ask, "قانون نيوتن الثاني: القوة تساوي الكتلة مضروبة في التسارع (F = ma)."); wrong {
		t.Fatal("Arabic reply flagged")
	}
	if _, wrong := wrongLanguage("what did I write about Newton?", "Rien."); wrong {
		t.Fatal("Latin questions are never flagged")
	}
	if _, wrong := wrongLanguage(ask, "19/11, 16:30"); wrong {
		t.Fatal("a reply with no words to judge isn't flagged")
	}
}

// An English answer to an Arabic question is sent back once, and the
// Arabic answer is what the user gets.
func TestRunnerRetriesInTheUsersLanguage(t *testing.T) {
	p := &scripted{locality: llm.Local, replies: []llm.Message{
		{Role: llm.RoleAssistant, Content: "Newton's second law: force equals mass times acceleration."},
		{Role: llm.RoleAssistant, Content: "قانون نيوتن الثاني: القوة تساوي الكتلة مضروبة في التسارع."},
	}}
	out := NewRunner(nil, nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(context.Background(), Request{Provider: p, Model: "m", Prompt: "ماذا كتبت عن قانون نيوتن الثاني؟", Limits: DefaultLimits()})
	if p.calls != 2 || !strings.Contains(out.Reply, "قانون") {
		t.Fatalf("%d calls, reply %q", p.calls, out.Reply)
	}
}

func TestStripCloser(t *testing.T) {
	cases := map[string]string{
		"Your appointment is at 4:30.\n\nLet me know if you need anything else!":      "Your appointment is at 4:30.",
		"Done. Feel free to ask if you want more changes.":                            "Done.",
		"Here's the list:\n- eggs\n- rice\n\nHope this helps!":                        "Here's the list:\n- eggs\n- rice",
		"I'll keep it short. Is there anything else you'd like me to add?":            "I'll keep it short.",
		"Let me know if you need anything else!":                                      "Let me know if you need anything else!", // only a closer: kept
		"The note says to let me know if the build fails, then ship it.":              "The note says to let me know if the build fails, then ship it.",
		"Your tasks for Friday are ready. Happy to help with the rest tomorrow, too.": "Your tasks for Friday are ready.",
	}
	for in, want := range cases {
		if got := stripCloser(in); got != want {
			t.Errorf("stripCloser(%q)\n got  %q\n want %q", in, got, want)
		}
	}
}

func TestLimitSurvivesTheNudge(t *testing.T) {
	first := "I can't empty the trash for you. However, I can help you restore any deleted notes you'd like to keep. Would you like me to list the notes in your trash so you can choose which ones to restore?"
	if l := limitSentence(first); l != "I can't empty the trash for you." {
		t.Fatalf("limit %q", l)
	}
	for _, r := range []string{
		"I can't find anything about that. Would you like me to search?", // the nudge's own target
		"I can't access your notes.",
		"Let me check your notes.",
	} {
		if l := limitSentence(r); l != "" {
			t.Errorf("%q: kept %q", r, l)
		}
	}
	final := "I have listed the notes in your trash. You can restore any of them."
	if got := keepLimit("I can't empty the trash for you.", final); got != "I can't empty the trash for you. "+final {
		t.Fatalf("%q", got)
	}
	if got := keepLimit("I can't empty the trash for you.", "I cannot empty it, but here it is."); got != "I cannot empty it, but here it is." {
		t.Fatal("a final reply that says so already is left alone")
	}
}

// End to end: the refusal from the nudged reply reaches the user.
func TestRunnerKeepsTheLimitAcrossTheNudge(t *testing.T) {
	p := &scripted{locality: llm.Local, replies: []llm.Message{
		{Role: llm.RoleAssistant, Content: "I can't empty the trash. Would you like me to list the notes in your trash?"},
		{Role: llm.RoleAssistant, Content: "Your trash holds two notes."},
	}}
	out := NewRunner(nil, nil, ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil }), nil).
		Run(context.Background(), Request{Provider: p, Model: "m", Prompt: "empty my trash please", Limits: DefaultLimits()})
	if !strings.HasPrefix(out.Reply, "I can't empty the trash.") {
		t.Fatalf("%d calls, reply %q", p.calls, out.Reply)
	}
}
