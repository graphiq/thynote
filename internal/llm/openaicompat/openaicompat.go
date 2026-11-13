// Package openaicompat speaks the OpenAI chat-completions dialect, which
// Groq (and many others) implement. Groq is the configured instance.
package openaicompat

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"

	"thynote/internal/llm"
)

type Provider struct {
	profile llm.Profile
	baseURL string
	key     string
}

// NewGroq returns a provider for Groq's free tier.
func NewGroq(key string) *Provider {
	return &Provider{
		baseURL: "https://api.groq.com/openai/v1",
		key:     key,
		profile: llm.Profile{
			ID:           "groq",
			Name:         "Groq",
			Locality:     llm.Cloud,
			NeedsKey:     true,
			DefaultModel: "openai/gpt-oss-20b", // passes thynote's agent evals; fast, generous free limits
			Summary:      "Open models served very fast from Groq's cloud. Free tier with rate limits.",
			DataFlow:     "Your message, the conversation, and any note content you approve are sent to Groq's servers in the US.",
			Retention:    "Groq says it does not train on API data. Check its policy for how long logs are kept.",
			Pros:         []string{"Very fast responses", "Strong open models", "Free tier"},
			Cons:         []string{"Note content leaves your device", "Daily and per-minute request limits", "No embeddings, so it can't power semantic search"},
			PolicyURL:    "https://groq.com/privacy-policy/",
		},
	}
}

func (p *Provider) Profile() llm.Profile { return p.profile }

func (p *Provider) headers() (map[string]string, error) {
	if p.key == "" {
		return nil, &llm.Error{Kind: llm.ErrAuth, Provider: p.profile.ID, Message: "no API key set"}
	}
	return map[string]string{"Authorization": "Bearer " + p.key}, nil
}

type message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"` // JSON encoded as a string
	} `json:"function"`
}

func (p *Provider) Chat(ctx context.Context, req llm.Request) (llm.Response, error) {
	h, err := p.headers()
	if err != nil {
		return llm.Response{}, err
	}
	body := map[string]any{
		"model":       req.Model,
		"messages":    toWire(req.Messages),
		"temperature": req.Temperature,
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, len(req.Tools))
		for i, t := range req.Tools {
			t.Parameters = nullableOptionals(t.Parameters)
			tools[i] = map[string]any{"type": "function", "function": t}
		}
		body["tools"] = tools
	}
	var out struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := llm.PostJSON(ctx, p.profile.ID, p.baseURL+"/chat/completions", h, body, &out); err != nil {
		return llm.Response{}, err
	}
	if len(out.Choices) == 0 {
		return llm.Response{}, &llm.Error{Kind: llm.ErrBadRequest, Provider: p.profile.ID, Message: "empty response"}
	}
	w := out.Choices[0].Message
	msg := llm.Message{Role: llm.RoleAssistant, Content: w.Content}
	for _, tc := range w.ToolCalls {
		args := json.RawMessage(tc.Function.Arguments)
		if !json.Valid(args) {
			args = json.RawMessage(`{}`)
		}
		msg.ToolCalls = append(msg.ToolCalls, llm.ToolCall{ID: tc.ID, Name: tc.Function.Name, Args: args})
	}
	return llm.Response{
		Message: msg,
		Usage:   llm.Usage{InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens},
	}, nil
}

func toWire(msgs []llm.Message) []message {
	out := make([]message, 0, len(msgs))
	for _, m := range msgs {
		w := message{Role: string(m.Role), Content: m.Content, ToolCallID: m.ToolCallID}
		for _, tc := range m.ToolCalls {
			c := toolCall{ID: tc.ID, Type: "function"}
			c.Function.Name = tc.Name
			c.Function.Arguments = string(tc.Args)
			w.ToolCalls = append(w.ToolCalls, c)
		}
		out = append(out, w)
	}
	return out
}

func (p *Provider) Models(ctx context.Context) ([]string, error) {
	h, err := p.headers()
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := llm.DoJSON(ctx, p.profile.ID, http.MethodGet, p.baseURL+"/models", h, nil, &out); err != nil {
		return nil, err
	}
	var ids []string
	for _, m := range out.Data {
		id := strings.ToLower(m.ID)
		if !strings.Contains(id, "whisper") && !strings.Contains(id, "tts") && !strings.Contains(id, "guard") && !strings.Contains(id, "orpheus") {
			ids = append(ids, m.ID) // chat-capable models only
		}
	}
	sort.Strings(ids)
	return ids, nil
}
