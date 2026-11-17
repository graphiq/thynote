// Package ollama talks to an Ollama server: on this computer by default, or
// on one of the user's own machines (host.go).
package ollama

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"thynote/internal/llm"
)

const DefaultURL = "http://localhost:11434"

type Provider struct {
	baseURL   string
	keepAlive any  // how long Ollama keeps the model loaded after a request
	think     bool // let reasoning models think before answering (slower)
	numCtx    int  // context window in tokens; 0 = Ollama's default (4096)
	token     string
	sizes     sync.Map
}

// SetToken sets a key sent as "Authorization: Bearer …", for an Ollama
// server behind a proxy that asks for one. Ollama itself needs none.
func (p *Provider) SetToken(token string) { p.token = strings.TrimSpace(token) }

// Headers are what every request to the server carries.
func (p *Provider) Headers() map[string]string { return AuthHeaders(p.token) }

// AuthHeaders is the header for a server key, or nil without one.
func AuthHeaders(token string) map[string]string {
	if token == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + token}
}

// SetContext sets the context window (tokens) for chat requests. Ollama's
// default, 4096, barely fits the assistant's instructions plus one long note.
func (p *Provider) SetContext(tokens int) { p.numCtx = tokens }

// New returns a provider. keepAlive is a duration like "5m", or "forever"
// to keep models loaded until thynote unloads them on exit. think lets
// reasoning models (qwen3, deepseek-r1…) think before answering.
func New(baseURL, keepAlive string, think bool) *Provider {
	if baseURL == "" {
		baseURL = DefaultURL
	}
	p := &Provider{baseURL: strings.TrimRight(baseURL, "/"), keepAlive: keepAlive, think: think}
	switch keepAlive {
	case "":
		p.keepAlive = "5m"
	case "forever":
		// "Until I quit" is a lease thynote keeps renewing while it runs
		// (localai.Manager.KeepLoaded), not Ollama's own "forever": that one
		// outlives a crashed thynote and holds the model until Ollama restarts.
		p.keepAlive = ForeverLease
	}
	return p
}

// ForeverLease is how long each renewal of "until I quit" keeps a model
// loaded; a crashed thynote frees it within this long.
const ForeverLease = "30m"

func (p *Provider) Profile() llm.Profile {
	prof := llm.Profile{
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
		Where:        string(Locate(p.baseURL)),
	}
	if prof.Where == string(ThisComputer) {
		return prof
	}
	// The user's own server: private to them, but text does cross a network.
	host := HostOf(p.baseURL)
	prof.Summary = "Models running on your own server at " + host + "."
	prof.DataFlow = "Your notes and messages go to your Ollama server at " + host + ", and nowhere else."
	prof.Retention = "Whatever that server keeps: Ollama itself stores no prompts, but check any proxy in front of it."
	prof.Pros = []string{"Private to your own machines", "Use a stronger GPU than this computer has", "No quotas"}
	prof.Cons = []string{"Needs that machine on and reachable", "Doesn't work offline"}
	switch {
	case !Encrypted(p.baseURL) && prof.Where == string(Internet):
		prof.DataFlow += " The connection isn't encrypted (http), so anyone along the way could read it: use https or a VPN like Tailscale."
		prof.Cons = append(prof.Cons, "Unencrypted over the internet")
	case !Encrypted(p.baseURL):
		prof.DataFlow += " It travels unencrypted over your local network."
	default:
		prof.DataFlow += " The connection is encrypted."
	}
	return prof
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
	if p.numCtx > 0 {
		body["options"].(map[string]any)["num_ctx"] = p.numCtx
	}
	// Only reasoning models accept "think"; others reject the field.
	if Thinks(req.Model) {
		body["think"] = p.think
	}
	if len(req.Tools) > 0 {
		tools := make([]tool, len(req.Tools))
		for i, t := range req.Tools {
			tools[i] = tool{Type: "function", Function: t}
		}
		body["tools"] = tools
	}
	if req.OnText != nil {
		return p.chatStream(ctx, req, body)
	}
	var out struct {
		Message         message `json:"message"`
		PromptEvalCount int     `json:"prompt_eval_count"`
		EvalCount       int     `json:"eval_count"`
	}
	if err := llm.PostJSON(ctx, "ollama", p.baseURL+"/api/chat", p.Headers(), body, &out); err != nil {
		return llm.Response{}, notFoundAsModelHint(err, req.Model)
	}
	return response(out.Message, out.PromptEvalCount, out.EvalCount), nil
}

// chatStream is Chat with the reply streamed: each piece of text goes to
// req.OnText as it's written, so the user sees the answer form instead of
// waiting for all of it. The result is the same as Chat's.
func (p *Provider) chatStream(ctx context.Context, req llm.Request, body map[string]any) (llm.Response, error) {
	body["stream"] = true
	var full message
	var content strings.Builder
	var inTok, outTok int
	err := llm.PostStream(ctx, "ollama", p.baseURL+"/api/chat", p.Headers(), body, func(line []byte) error {
		var chunk struct {
			Message         message `json:"message"`
			Done            bool    `json:"done"`
			PromptEvalCount int     `json:"prompt_eval_count"`
			EvalCount       int     `json:"eval_count"`
			Error           string  `json:"error"`
		}
		if err := json.Unmarshal(line, &chunk); err != nil {
			return &llm.Error{Kind: llm.ErrBadRequest, Provider: "ollama", Message: "unexpected response: " + err.Error()}
		}
		if chunk.Error != "" {
			return &llm.Error{Kind: llm.ErrBadRequest, Provider: "ollama", Message: chunk.Error}
		}
		if d := chunk.Message.Content; d != "" {
			content.WriteString(d)
			req.OnText(d)
		}
		full.ToolCalls = append(full.ToolCalls, chunk.Message.ToolCalls...)
		if chunk.Done {
			inTok, outTok = chunk.PromptEvalCount, chunk.EvalCount
		}
		return nil
	})
	if err != nil {
		return llm.Response{}, notFoundAsModelHint(err, req.Model)
	}
	full.Content = content.String()
	return response(full, inTok, outTok), nil
}

func response(m message, inTok, outTok int) llm.Response {
	msg := llm.Message{Role: llm.RoleAssistant, Content: m.Content}
	for i, tc := range m.ToolCalls {
		msg.ToolCalls = append(msg.ToolCalls, llm.ToolCall{
			ID:   fmt.Sprintf("call_%d", i),
			Name: tc.Function.Name,
			Args: tc.Function.Arguments,
		})
	}
	return llm.Response{Message: msg, Usage: llm.Usage{InputTokens: inTok, OutputTokens: outTok}}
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
	if err := llm.DoJSON(ctx, "ollama", http.MethodGet, p.baseURL+"/api/tags", p.Headers(), nil, &out); err != nil {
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
	err := llm.PostJSON(ctx, "ollama", p.baseURL+"/api/embed", p.Headers(), map[string]any{"model": model, "input": texts, "keep_alive": p.keepAlive}, &out)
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

// Thinks reports whether a model can think before answering (and so accepts
// Ollama's "think" switch).
func Thinks(model string) bool {
	m := strings.ToLower(model)
	for _, family := range []string{"qwen3", "deepseek-r1", "gpt-oss", "magistral", "qwq", "phi4-reasoning"} {
		if strings.HasPrefix(m, family) {
			return true
		}
	}
	return false
}

// ParamsB is the model's size in billions of parameters, as Ollama reports it
// ("3.2B" → 3.2). 0 if unknown. Cached per model.
func (p *Provider) ParamsB(ctx context.Context, model string) float64 {
	if v, ok := p.sizes.Load(model); ok {
		return v.(float64)
	}
	var out struct {
		Details struct {
			ParameterSize string `json:"parameter_size"`
		} `json:"details"`
	}
	if err := llm.PostJSON(ctx, "ollama", p.baseURL+"/api/show", p.Headers(), map[string]any{"model": model}, &out); err != nil {
		return 0
	}
	s := strings.ToUpper(strings.TrimSpace(out.Details.ParameterSize))
	scale := 1.0
	switch {
	case strings.HasSuffix(s, "B"):
		s = strings.TrimSuffix(s, "B")
	case strings.HasSuffix(s, "M"):
		s, scale = strings.TrimSuffix(s, "M"), 0.001
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0
	}
	p.sizes.Store(model, n*scale)
	return n * scale
}
