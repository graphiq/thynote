package app

import (
	"context"
	"time"

	"thynote/internal/agent"
	"thynote/internal/llm"
	"thynote/internal/providers"
)

type AgentAPI struct{ a *App }

// Turn is one prior exchange in the conversation, sent by the UI so the
// backend stays stateless between requests.
type Turn struct {
	Role    string `json:"role"` // user | assistant
	Content string `json:"content"`
}

// Ask runs one request. requestID lets the UI cancel it. Progress and
// approval prompts arrive as "agent:event" events.
func (g *AgentAPI) Ask(requestID string, history []Turn, prompt string) (agent.Outcome, error) {
	a := g.a
	cfg, err := a.settings.Load(a.ctx)
	if err != nil {
		return agent.Outcome{}, err
	}
	provider, err := providers.New(cfg.ChatProvider, cfg, a.secrets)
	if err != nil {
		return agent.Outcome{}, err
	}

	ctx, cancel := context.WithCancel(a.ctx)
	a.runs.Store(requestID, cancel)
	defer func() {
		a.runs.Delete(requestID)
		cancel()
	}()

	observe := func(e agent.Event) { a.emit("agent:event", e) }
	if cfg.ChatProvider == "ollama" {
		a.ensureOllama(ctx) // if it fails, the run reports Ollama as unreachable
		// Load the model before the clock starts: a cold load can outlast
		// the per-call limit. If this fails, the run reports why.
		observe(agent.Event{Kind: "thinking", Text: "Loading " + cfg.ChatModel + "…"})
		a.local.Preload(ctx, cfg.ChatModel)
	}

	label := ""
	if active, _ := a.schedule.Active(ctx); active != nil {
		label = active.Title
	}
	msgs := make([]llm.Message, 0, len(history))
	for _, t := range history {
		if t.Role == "user" || t.Role == "assistant" {
			msgs = append(msgs, llm.Message{Role: llm.Role(t.Role), Content: t.Content})
		}
	}
	lim := agent.DefaultLimits()
	lim.MaxSteps = cfg.MaxSteps
	lim.Timeout = time.Duration(cfg.TimeoutSec) * time.Second

	out := a.runner.Run(ctx, agent.Request{
		Provider: provider, Model: cfg.ChatModel, History: msgs, Prompt: prompt, Context: label, Limits: lim,
		Observe: observe,
	})
	return out, nil
}

func (g *AgentAPI) Cancel(requestID string) {
	if c, ok := g.a.runs.Load(requestID); ok {
		c.(context.CancelFunc)()
	}
}

// Resolve answers an approval prompt: "deny", "once" or "run".
func (g *AgentAPI) Resolve(approvalID, decision string) {
	g.a.approver.resolve(approvalID, agent.Decision(decision))
}

func (g *AgentAPI) Undo(actionID string) error { return g.a.runner.Undo(g.a.ctx, actionID) }

func (g *AgentAPI) Runs(limit int) ([]agent.RunSummary, error) {
	return g.a.journal.Runs(g.a.ctx, limit)
}

func (g *AgentAPI) Trace(runID string) ([]agent.TraceEvent, error) {
	return g.a.journal.Trace(g.a.ctx, runID)
}
