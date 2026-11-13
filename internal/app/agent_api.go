package app

import (
	"context"
	"time"

	"thynote/internal/agent"
	"thynote/internal/llm"
	"thynote/internal/localai"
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
// approval prompts arrive as "agent:event" events. mentions are ids of
// notes the user @mentioned; their text goes with the prompt.
func (g *AgentAPI) Ask(requestID string, history []Turn, prompt string, mentions []string) (agent.Outcome, error) {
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
		a.local.Preload(ctx, cfg.ChatModel, cfg.LocalContext)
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
		Notes:   a.attachNotes(ctx, mentions),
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

// maxSelection caps what one "ask about a selection" sends.
const maxSelection = 8000 // characters

const selectionSystem = `You help with a passage from the user's notes.
Do exactly what they ask about the passage, using only the passage and general knowledge.
Be brief: plain sentences or a short list. No preamble, no closing remarks.`

// AskSelection answers one request about selected text: a single model
// call with no tools, so nothing but the selection and the request is sent,
// and nothing is changed. It uses the assistant's model or the local one,
// per Settings. requestID lets the UI cancel it.
func (g *AgentAPI) AskSelection(requestID, request, selection string) (agent.Outcome, error) {
	a := g.a
	cfg := a.config()
	ctx, cancel := context.WithCancel(a.ctx)
	a.runs.Store(requestID, cancel)
	defer func() {
		a.runs.Delete(requestID)
		cancel()
	}()

	provider, model, err := a.modelFor(ctx, cfg, cfg.SelectionModel)
	if err != nil {
		return agent.Outcome{}, err
	}
	if len([]rune(selection)) > maxSelection {
		selection = string([]rune(selection)[:maxSelection]) + "…"
	}
	lim := agent.DefaultLimits()
	lim.MaxSteps = 1
	lim.Timeout = time.Duration(cfg.TimeoutSec) * time.Second
	return a.runner.Run(ctx, agent.Request{
		Provider: provider, Model: model, Limits: lim, NoTools: true, System: selectionSystem,
		Prompt: request + "\n\nPassage:\n\"\"\"\n" + selection + "\n\"\"\"",
	}), nil
}

// Limits on what @mentions attach to one message.
const (
	maxMentions    = 5
	maxMentionText = 4000 // characters per note
)

// attachNotes loads the mentioned notes' text (deleted ones are skipped).
func (a *App) attachNotes(ctx context.Context, ids []string) []agent.AttachedNote {
	var out []agent.AttachedNote
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || len(out) == maxMentions {
			continue
		}
		seen[id] = true
		title, plain, err := a.notes.Plain(ctx, id)
		if err != nil {
			continue
		}
		if r := []rune(plain); len(r) > maxMentionText {
			plain = string(r[:maxMentionText]) + "\n[…the rest of this note was left out]"
		}
		out = append(out, agent.AttachedNote{ID: id, Title: title, Text: plain})
	}
	return out
}

// Warm loads the local chat model in the background when the assistant pane
// opens, so the load (several seconds for a large model) happens while the
// user types instead of after they send. No-op for cloud providers.
func (g *AgentAPI) Warm() {
	a := g.a
	cfg := a.config()
	if cfg.ChatProvider != "ollama" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, localai.PreloadTimeout)
		defer cancel()
		a.ensureOllama(ctx)                                   // starts it if thynote manages Ollama; otherwise it may already be running
		a.local.Preload(ctx, cfg.ChatModel, cfg.LocalContext) // fails quietly if Ollama isn't up
	}()
}
