// Package llm is the seam between thynote and language models. Everything
// above it (agent, search) talks to these types; everything provider
// specific lives in a subpackage.
package llm

import (
	"context"
	"encoding/json"
)

type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`  // assistant asking for tools
	ToolCallID string     `json:"toolCallId,omitempty"` // tool result answering a call
	ToolName   string     `json:"toolName,omitempty"`   // tool result: which tool
}

type ToolCall struct {
	ID   string          `json:"id"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
	// Signature is opaque provider state that must be echoed back with the
	// call (Gemini "thought signatures"). Empty for most providers.
	Signature string `json:"signature,omitempty"`
}

// ToolSpec describes a callable tool. Parameters is a JSON Schema object.
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

type Request struct {
	Model       string
	Messages    []Message
	Tools       []ToolSpec
	Temperature float64
	// OnText, if set, receives the reply's text as it's written (providers
	// that stream; others ignore it and return the whole reply at once).
	OnText func(delta string)
}

type Usage struct {
	InputTokens  int `json:"inputTokens"`
	OutputTokens int `json:"outputTokens"`
}

type Response struct {
	Message Message
	Usage   Usage
}

// Provider is a source of chat models.
type Provider interface {
	Profile() Profile
	Models(ctx context.Context) ([]string, error)
	Chat(ctx context.Context, req Request) (Response, error)
}

// Embedder turns text into vectors for semantic search. A provider may
// implement both interfaces.
type Embedder interface {
	Embed(ctx context.Context, model string, texts []string) ([][]float32, error)
}

type Locality string

const (
	Local Locality = "local"
	Cloud Locality = "cloud"
)

// Profile is what the user reads before choosing a provider. It must be
// plain, specific and honest: where data goes, who keeps it, what it costs.
type Profile struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Locality     Locality `json:"locality"`
	NeedsKey     bool     `json:"needsKey"`
	DefaultModel string   `json:"defaultModel"`
	EmbedModel   string   `json:"embedModel,omitempty"` // empty: cannot embed
	Summary      string   `json:"summary"`
	DataFlow     string   `json:"dataFlow"`  // where your text physically goes
	Retention    string   `json:"retention"` // what the provider says it keeps
	Pros         []string `json:"pros"`
	Cons         []string `json:"cons"`
	PolicyURL    string   `json:"policyUrl,omitempty"`
	// Where, for local providers: "this-computer", "local-network" or
	// "internet" (the user's own server, reached over the internet).
	Where string `json:"where,omitempty"`
}
