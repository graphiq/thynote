package smarttasks

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"thynote/internal/llm"
	"thynote/internal/notes"
	"thynote/internal/store"
	"thynote/internal/tasks"
)

// fake answers with a fixed task list and records what it was sent.
type fake struct {
	reply string
	sent  []string
}

func (f *fake) Profile() llm.Profile                     { return llm.Profile{ID: "fake"} }
func (f *fake) Models(context.Context) ([]string, error) { return nil, nil }
func (f *fake) Chat(_ context.Context, r llm.Request) (llm.Response, error) {
	f.sent = append(f.sent, r.Messages[len(r.Messages)-1].Content)
	return llm.Response{Message: llm.Message{Content: f.reply}, Usage: llm.Usage{InputTokens: 100, OutputTokens: 20}}, nil
}

func TestScanSendsOnlyNewLooseLinesAndRespectsDismissal(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	ns, ts := notes.NewService(db), tasks.NewService(db, true)
	n, _ := ns.CreateFromText(ctx, "Lab", "", "")
	s := New(db, ts)
	p := &fake{reply: "```json\n{\"tasks\":[{\"text\":\"email the lab about the RA position\",\"due\":\"friday\"}]}\n```"}

	plain := strings.Join([]string{
		"Great lecture on heaps today.",
		"I should probably email the lab about the RA position by friday.",
		"[ ] write up the report",         // a checkbox: the rules have it
		"Remember to buy a new notebook.", // the rules catch this too
		"ok",                              // too short
	}, "\n")
	res, err := s.Scan(ctx, p, "m", n.ID, plain)
	if err != nil || res.Added != 1 || res.Sent != 2 {
		t.Fatalf("first scan: %+v %v", res, err)
	}
	if strings.Contains(p.sent[0], "write up the report") || strings.Contains(p.sent[0], "notebook") {
		t.Fatalf("sent lines the rules already handle:\n%s", p.sent[0])
	}

	// Nothing new → no request at all.
	if res, _ := s.Scan(ctx, p, "m", n.ID, plain); res.Sent != 0 || len(p.sent) != 1 {
		t.Fatalf("re-scan of unchanged note made a request: %+v", res)
	}

	// Dismissed suggestions never come back, even if the model repeats them.
	list, _ := ts.List(ctx, true)
	if len(list) != 1 || list[0].Source != tasks.SourceSuggested || list[0].DueAt == nil {
		t.Fatalf("suggested task: %+v", list)
	}
	ts.Dismiss(ctx, list[0].ID)
	res, _ = s.Scan(ctx, p, "m", n.ID, plain+"\nAlso need to sort out the lab email thing.")
	if res.Sent != 1 || res.Added != 0 {
		t.Fatalf("after dismissal: %+v", res)
	}
	if list, _ := ts.List(ctx, true); len(list) != 0 {
		t.Fatalf("dismissed task came back: %+v", list)
	}
}
