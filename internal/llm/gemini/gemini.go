// Package gemini talks to Google's Gemini API (free tier).
package gemini

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"thynote/internal/llm"
)

const baseURL = "https://generativelanguage.googleapis.com/v1beta"

type Provider struct {
	key string
}

func New(key string) *Provider { return &Provider{key: key} }

func (p *Provider) Profile() llm.Profile {
	return llm.Profile{
		ID:           "gemini",
		Name:         "Gemini",
		Locality:     llm.Cloud,
		NeedsKey:     true,
		DefaultModel: "gemini-2.5-flash",
		EmbedModel:   "gemini-embedding-001",
		Summary:      "Google's models, free tier through Google AI Studio.",
		DataFlow:     "Your message, the conversation, and any note content you approve are sent to Google. If you use it for semantic search, note text is sent to be embedded.",
		Retention:    "On the free tier, Google may use what you send to improve its products, and people may review it. Don't send anything sensitive.",
		Pros:         []string{"Very capable models", "Long context", "Can also power semantic search"},
		Cons:         []string{"Free-tier content may be used for training and seen by human reviewers", "Note content leaves your device", "Rate limits"},
		PolicyURL:    "https://ai.google.dev/gemini-api/terms",
	}
}

func (p *Provider) headers() (map[string]string, error) {
	if p.key == "" {
		return nil, &llm.Error{Kind: llm.ErrAuth, Provider: "gemini", Message: "no API key set"}
	}
	return map[string]string{"x-goog-api-key": p.key}, nil
}

type part struct {
	Text             string        `json:"text,omitempty"`
	FunctionCall     *functionCall `json:"functionCall,omitempty"`
	FunctionResponse *functionResp `json:"functionResponse,omitempty"`
	ThoughtSignature string        `json:"thoughtSignature,omitempty"`
	Thought          bool          `json:"thought,omitempty"`
}

type functionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

type functionResp struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type content struct {
	Role  string `json:"role,omitempty"`
	Parts []part `json:"parts"`
}

func (p *Provider) Chat(ctx context.Context, req llm.Request) (llm.Response, error) {
	h, err := p.headers()
	if err != nil {
		return llm.Response{}, err
	}
	system, contents := toWire(req.Messages)
	body := map[string]any{
		"contents":         contents,
		"generationConfig": map[string]any{"temperature": req.Temperature},
	}
	if system != "" {
		body["systemInstruction"] = content{Parts: []part{{Text: system}}}
	}
	if len(req.Tools) > 0 {
		body["tools"] = []map[string]any{{"functionDeclarations": declarations(req.Tools)}}
	}
	var out struct {
		Candidates []struct {
			Content      content `json:"content"`
			FinishReason string  `json:"finishReason"`
		} `json:"candidates"`
		UsageMetadata struct {
			PromptTokenCount     int `json:"promptTokenCount"`
			CandidatesTokenCount int `json:"candidatesTokenCount"`
		} `json:"usageMetadata"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
	}
	url := fmt.Sprintf("%s/models/%s:generateContent", baseURL, req.Model)
	if err := llm.PostJSON(ctx, "gemini", url, h, body, &out); err != nil {
		return llm.Response{}, err
	}
	if len(out.Candidates) == 0 {
		reason := out.PromptFeedback.BlockReason
		if reason == "" {
			reason = "no candidates"
		}
		return llm.Response{}, &llm.Error{Kind: llm.ErrBadRequest, Provider: "gemini", Message: "blocked: " + reason}
	}
	msg := llm.Message{Role: llm.RoleAssistant}
	var text strings.Builder
	for i, pt := range out.Candidates[0].Content.Parts {
		switch {
		case pt.Thought:
			continue
		case pt.FunctionCall != nil:
			args := pt.FunctionCall.Args
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			msg.ToolCalls = append(msg.ToolCalls, llm.ToolCall{
				ID: fmt.Sprintf("call_%d", i), Name: pt.FunctionCall.Name, Args: args, Signature: pt.ThoughtSignature,
			})
		default:
			text.WriteString(pt.Text)
		}
	}
	msg.Content = text.String()
	return llm.Response{
		Message: msg,
		Usage:   llm.Usage{InputTokens: out.UsageMetadata.PromptTokenCount, OutputTokens: out.UsageMetadata.CandidatesTokenCount},
	}, nil
}

// declarations drops empty parameter schemas, which Gemini rejects.
func declarations(tools []llm.ToolSpec) []llm.ToolSpec {
	out := make([]llm.ToolSpec, len(tools))
	for i, t := range tools {
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if json.Unmarshal(t.Parameters, &schema) == nil && len(schema.Properties) == 0 {
			t.Parameters = nil
		}
		out[i] = t
	}
	return out
}

// toWire maps our messages onto Gemini contents. Consecutive tool results
// are merged into one "user" turn, as the API expects.
func toWire(msgs []llm.Message) (system string, out []content) {
	for _, m := range msgs {
		switch m.Role {
		case llm.RoleSystem:
			system += m.Content + "\n"
		case llm.RoleUser:
			out = append(out, content{Role: "user", Parts: []part{{Text: m.Content}}})
		case llm.RoleAssistant:
			c := content{Role: "model"}
			if m.Content != "" {
				c.Parts = append(c.Parts, part{Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				c.Parts = append(c.Parts, part{FunctionCall: &functionCall{Name: tc.Name, Args: tc.Args}, ThoughtSignature: tc.Signature})
			}
			out = append(out, c)
		case llm.RoleTool:
			p := part{FunctionResponse: &functionResp{Name: m.ToolName, Response: map[string]any{"result": m.Content}}}
			if n := len(out); n > 0 && out[n-1].Role == "user" && out[n-1].Parts[0].FunctionResponse != nil {
				out[n-1].Parts = append(out[n-1].Parts, p)
			} else {
				out = append(out, content{Role: "user", Parts: []part{p}})
			}
		}
	}
	return strings.TrimSpace(system), out
}

func (p *Provider) Models(ctx context.Context) ([]string, error) {
	h, err := p.headers()
	if err != nil {
		return nil, err
	}
	var out struct {
		Models []struct {
			Name    string   `json:"name"`
			Methods []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := llm.DoJSON(ctx, "gemini", http.MethodGet, baseURL+"/models?pageSize=200", h, nil, &out); err != nil {
		return nil, err
	}
	var names []string
	for _, m := range out.Models {
		if slices.Contains(m.Methods, "generateContent") {
			names = append(names, strings.TrimPrefix(m.Name, "models/"))
		}
	}
	return names, nil
}

func (p *Provider) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	h, err := p.headers()
	if err != nil {
		return nil, err
	}
	reqs := make([]map[string]any, len(texts))
	for i, t := range texts {
		reqs[i] = map[string]any{"model": "models/" + model, "content": content{Parts: []part{{Text: t}}}}
	}
	var out struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	url := fmt.Sprintf("%s/models/%s:batchEmbedContents", baseURL, model)
	if err := llm.PostJSON(ctx, "gemini", url, h, map[string]any{"requests": reqs}, &out); err != nil {
		return nil, err
	}
	vecs := make([][]float32, len(out.Embeddings))
	for i, e := range out.Embeddings {
		vecs[i] = e.Values
	}
	return vecs, nil
}
