// Package ollama talks to a local Ollama server. Nothing leaves the machine.
package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"thynote/internal/llm"
)

const DefaultURL = "http://localhost:11434"

type Provider struct {
	baseURL   string
	keepAlive any // how long Ollama keeps the model loaded after a request
}

// New returns a provider. keepAlive is a duration like "5m", or "forever"
// to keep models loaded until thynote unloads them on exit.
func New(baseURL, keepAlive string) *Provider {
	if baseURL == "" {
		baseURL = DefaultURL
	}
	p := &Provider{baseURL: strings.TrimRight(baseURL, "/"), keepAlive: keepAlive}
	switch keepAlive {
	case "":
		p.keepAlive = "5m"
	case "forever":
		p.keepAlive = -1
	}
	return p
}

func (p *Provider) Profile() llm.Profile {
	return llm.Profile{
		ID:           "ollama",
		Name:         "Ollama",
		Locality:     llm.Local,
		DefaultModel: "llama3.2",
		EmbedModel:   "nomic-embed-text",
		Summary:      "Models running on this computer.",
		DataFlow:     "Your notes and messages stay on this device. Requests go to " + p.baseURL + ".",
		Retention:    "Nothing is stored outside thynote's own database.",
		Pros:         []string{"Fully private", "Works offline", "No quotas"},
		Cons:         []string{"Needs Ollama installed and a model pulled", "Slower and less capable than large cloud models", "Uses your CPU/GPU and memory"},
		PolicyURL:    "https://ollama.com",
	}
}

type message struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []toolCall `json:"tool_calls,omitempty"`
	ToolName  string     `json:"tool_name,omitempty"`
}

type toolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type tool struct {
	Type     string       `json:"type"`
	Function llm.ToolSpec `json:"function"`
}

func (p *Provider) Chat(ctx context.Context, req llm.Request) (llm.Response, error) {
	body := map[string]any{
		"model":      req.Model,
		"messages":   toWire(req.Messages),
		"stream":     false,
		"keep_alive": p.keepAlive,
		"options":    map[string]any{"temperature": req.Temperature},
	}
	if len(req.Tools) > 0 {
		tools := make([]tool, len(req.Tools))
		for i, t := range req.Tools {
			tools[i] = tool{Type: "function", Function: t}
		}
		body["tools"] = tools
	}
	var out struct {
		Message         message `json:"message"`
		PromptEvalCount int     `json:"prompt_eval_count"`
		EvalCount       int     `json:"eval_count"`
	}
	if err := llm.PostJSON(ctx, "ollama", p.baseURL+"/api/chat", nil, body, &out); err != nil {
		return llm.Response{}, notFoundAsModelHint(err, req.Model)
	}
	msg := llm.Message{Role: llm.RoleAssistant, Content: out.Message.Content}
	for i, tc := range out.Message.ToolCalls {
		msg.ToolCalls = append(msg.ToolCalls, llm.ToolCall{
			ID:   fmt.Sprintf("call_%d", i),
			Name: tc.Function.Name,
			Args: tc.Function.Arguments,
		})
	}
	return llm.Response{Message: msg, Usage: llm.Usage{InputTokens: out.PromptEvalCount, OutputTokens: out.EvalCount}}, nil
}

func toWire(msgs []llm.Message) []message {
	out := make([]message, 0, len(msgs))
	for _, m := range msgs {
		w := message{Role: string(m.Role), Content: m.Content, ToolName: m.ToolName}
		for _, tc := range m.ToolCalls {
			var c toolCall
			c.Function.Name = tc.Name
			c.Function.Arguments = tc.Args
			w.ToolCalls = append(w.ToolCalls, c)
		}
		out = append(out, w)
	}
	return out
}

func (p *Provider) Models(ctx context.Context) ([]string, error) {
	var out struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := llm.DoJSON(ctx, "ollama", http.MethodGet, p.baseURL+"/api/tags", nil, nil, &out); err != nil {
		return nil, err
	}
	names := make([]string, len(out.Models))
	for i, m := range out.Models {
		names[i] = strings.TrimSuffix(m.Name, ":latest")
	}
	return names, nil
}

func (p *Provider) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	var out struct {
		Embeddings [][]float32 `json:"embeddings"`
	}
	err := llm.PostJSON(ctx, "ollama", p.baseURL+"/api/embed", nil, map[string]any{"model": model, "input": texts, "keep_alive": p.keepAlive}, &out)
	if err != nil {
		return nil, notFoundAsModelHint(err, model)
	}
	return out.Embeddings, nil
}

// Ollama answers 404 for models that aren't pulled; say so plainly.
func notFoundAsModelHint(err error, model string) error {
	if e, ok := err.(*llm.Error); ok && e.Kind == llm.ErrBadRequest && strings.Contains(e.Message, "404") {
		e.Message = fmt.Sprintf("model %q isn't installed — run `ollama pull %s`", model, model)
	}
	return err
}
