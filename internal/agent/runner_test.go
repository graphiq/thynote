package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"thynote/internal/llm"
)

// scripted replays canned model responses.
type scripted struct {
	locality llm.Locality
	replies  []llm.Message
	calls    int
	seen     [][]llm.Message
}

func (s *scripted) Profile() llm.Profile {
	return llm.Profile{ID: "fake", Name: "Fake", Locality: s.locality}
}
func (s *scripted) Models(context.Context) ([]string, error) { return nil, nil }
func (s *scripted) Chat(_ context.Context, req llm.Request) (llm.Response, error) {
	s.seen = append(s.seen, req.Messages)
	m := s.replies[min(s.calls, len(s.replies)-1)]
	s.calls++
	return llm.Response{Message: m}, nil
}

func call(name string) llm.Message {
	return llm.Message{Role: llm.RoleAssistant, ToolCalls: []llm.ToolCall{{ID: "1", Name: name, Args: json.RawMessage(`{}`)}}}
}

func secretTool(ran *int) Tool {
	return Tool{Name: "peek", Effect: Read, Egress: true, Params: `{"type":"object","properties":{}}`,
		Run: func(context.Context, json.RawMessage) (Result, error) {
			*ran++
			return Result{Output: "SECRET NOTE"}, nil
		}}
}

func limits() Limits {
	l := DefaultLimits()
	l.MaxSteps, l.Timeout = 3, 5*time.Second
	return l
}

func TestStepLimitEndsRunCleanly(t *testing.T) {
	ran := 0
	p := &scripted{locality: llm.Local, replies: []llm.Message{call("peek")}} // loops forever
	out := NewRunner([]Tool{secretTool(&ran)}, nil, nil, nil).Run(context.Background(), Request{Provider: p, Prompt: "hi", Limits: limits()})
	if out.Status != StatusStepLimit || out.Steps != 3 || out.Hint == "" {
		t.Fatalf("got status=%s steps=%d hint=%q", out.Status, out.Steps, out.Hint)
	}
}

func TestCloudEgressDeniedNeverReachesModel(t *testing.T) {
	ran := 0
	var preview string
	deny := ApproverFunc(func(_ context.Context, r ApprovalRequest) (Decision, error) { preview = r.Preview; return Deny, nil })
	p := &scripted{locality: llm.Cloud, replies: []llm.Message{call("peek"), {Role: llm.RoleAssistant, Content: "ok"}}}
	out := NewRunner([]Tool{secretTool(&ran)}, nil, deny, nil).Run(context.Background(), Request{Provider: p, Prompt: "hi", Limits: limits()})

	if out.Status != StatusDone {
		t.Fatalf("status %s", out.Status)
	}
	if preview != "SECRET NOTE" {
		t.Errorf("user should preview exactly what would be sent, got %q", preview)
	}
	for _, m := range p.seen[len(p.seen)-1] {
		if strings.Contains(m.Content, "SECRET") {
			t.Fatal("denied content was sent to the cloud model")
		}
	}
}

func TestLocalEgressNeedsNoApproval(t *testing.T) {
	ran := 0
	never := ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) {
		t.Fatal("local reads must not prompt")
		return Deny, nil
	})
	p := &scripted{locality: llm.Local, replies: []llm.Message{call("peek"), {Role: llm.RoleAssistant, Content: "ok"}}}
	NewRunner([]Tool{secretTool(&ran)}, nil, never, nil).Run(context.Background(), Request{Provider: p, Prompt: "hi", Limits: limits()})
	if ran != 1 {
		t.Fatalf("tool ran %d times", ran)
	}
}

func TestDestructiveRunsOnlyAfterApproval(t *testing.T) {
	ran := 0
	tool := Tool{Name: "wipe", Effect: Destructive, Params: `{"type":"object","properties":{}}`,
		Run: func(context.Context, json.RawMessage) (Result, error) {
			ran++
			return Result{Output: "gone", Undo: func(context.Context) error { ran--; return nil }}, nil
		}}
	allow := ApproverFunc(func(context.Context, ApprovalRequest) (Decision, error) { return AllowOnce, nil })
	p := &scripted{locality: llm.Local, replies: []llm.Message{call("wipe"), {Role: llm.RoleAssistant, Content: "done"}}}
	r := NewRunner([]Tool{tool}, nil, allow, nil)
	out := r.Run(context.Background(), Request{Provider: p, Prompt: "wipe", Limits: limits()})
	if ran != 1 || len(out.Actions) != 1 || !out.Actions[0].CanUndo {
		t.Fatalf("ran=%d actions=%+v", ran, out.Actions)
	}
	if err := r.Undo(context.Background(), out.Actions[0].ID); err != nil || ran != 0 {
		t.Fatalf("undo failed: %v ran=%d", err, ran)
	}
}

func TestProviderFailureGivesHint(t *testing.T) {
	p := failing{}
	out := NewRunner(nil, nil, nil, nil).Run(context.Background(), Request{Provider: p, Prompt: "hi", Limits: limits()})
	if out.Status != StatusFailed || !strings.Contains(out.Hint, "API key") {
		t.Fatalf("got %s %q", out.Status, out.Hint)
	}
}

type failing struct{}

func (failing) Profile() llm.Profile                     { return llm.Profile{ID: "groq", Locality: llm.Cloud} }
func (failing) Models(context.Context) ([]string, error) { return nil, nil }
func (failing) Chat(context.Context, llm.Request) (llm.Response, error) {
	return llm.Response{}, &llm.Error{Kind: llm.ErrAuth, Provider: "groq", Message: "401"}
}
