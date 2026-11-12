package agent

import (
	"encoding/json"
	"fmt"
	"strings"

	"thynote/internal/llm"
)

// textToolCall recovers a tool call a model wrote as text, e.g.
//
//	Let me search again. {"name": "search_notes", "parameters": {"query": "…"}}
//
// It only accepts a JSON object at the end of the reply naming one of the
// tools on offer, so ordinary answers that happen to contain JSON pass
// through untouched. It returns the prose before the call and the call.
func textToolCall(content string, tools map[string]Tool, step int) (string, llm.ToolCall, bool) {
	s := strings.TrimSpace(content)
	s = strings.TrimSpace(strings.TrimSuffix(s, "```")) // a fenced call
	if !strings.HasSuffix(s, "}") {
		return content, llm.ToolCall{}, false
	}
	start := strings.LastIndex(s, `{"name"`)
	if start < 0 {
		return content, llm.ToolCall{}, false
	}
	var call struct {
		Name       string          `json:"name"`
		Parameters json.RawMessage `json:"parameters"`
		Arguments  json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal([]byte(s[start:]), &call) != nil {
		return content, llm.ToolCall{}, false
	}
	if _, known := tools[call.Name]; !known {
		return content, llm.ToolCall{}, false
	}
	args := call.Parameters
	if len(args) == 0 {
		args = call.Arguments
	}
	if len(args) == 0 || args[0] != '{' {
		args = json.RawMessage(`{}`)
	}
	prose := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s[:start]), "```json"))
	return prose, llm.ToolCall{ID: fmt.Sprintf("text_%d", step), Name: call.Name, Args: args}, true
}
