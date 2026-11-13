package ollama

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"thynote/internal/llm"
)

// A streamed reply arrives piece by piece and adds up to the same result
// the non-streamed call gives: text, tool calls and token counts.
func TestChatStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lines := []string{
			`{"message":{"role":"assistant","content":"Hel"},"done":false}`,
			`{"message":{"role":"assistant","content":"lo"},"done":false}`,
			`{"message":{"role":"assistant","content":"","tool_calls":[{"function":{"name":"search_notes","arguments":{"query":"x"}}}]},"done":false}`,
			`{"message":{"role":"assistant","content":""},"done":true,"prompt_eval_count":12,"eval_count":3}`,
		}
		w.Write([]byte(strings.Join(lines, "\n") + "\n"))
	}))
	defer srv.Close()
	var got strings.Builder
	resp, err := New(srv.URL, "5m", false).Chat(context.Background(), llm.Request{Model: "m", OnText: func(d string) { got.WriteString(d) }})
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != "Hello" || resp.Message.Content != "Hello" {
		t.Fatalf("text: streamed %q, final %q", got.String(), resp.Message.Content)
	}
	if len(resp.Message.ToolCalls) != 1 || resp.Message.ToolCalls[0].Name != "search_notes" {
		t.Fatalf("tool calls: %+v", resp.Message.ToolCalls)
	}
	if resp.Usage.InputTokens != 12 || resp.Usage.OutputTokens != 3 {
		t.Fatalf("usage: %+v", resp.Usage)
	}
}

func TestChatStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"error":"model ran out of memory"}` + "\n"))
	}))
	defer srv.Close()
	_, err := New(srv.URL, "5m", false).Chat(context.Background(), llm.Request{Model: "m", OnText: func(string) {}})
	if err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Fatalf("got %v", err)
	}
}
