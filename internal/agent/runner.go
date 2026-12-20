// Package agent runs a bounded tool-using loop over any llm.Provider.
//
//	prompt ─▶ model ─▶ tool calls? ──no──▶ reply
//	            ▲          │yes
//	            │          ▼
//	            │     needs approval? ──yes──▶ human (Approver) ──deny──┐
//	            │          │no / allowed                                │
//	            │          ▼                                            │
//	            └──── run tool (undo kept) ◀────────────────────────────┘
//
// Every arrow is written to the Journal. Limits (steps, wall clock, per
// call timeout, output size) bound the loop; hitting one ends the run with
// a clear status instead of an error.
package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"thynote/internal/llm"
	"thynote/internal/notes"
	"thynote/internal/telemetry"
)

type Limits struct {
	MaxSteps        int           // model calls per request
	Timeout         time.Duration // whole request
	CallTimeout     time.Duration // one model call
	ApprovalTimeout time.Duration // unanswered approvals count as denied
	MaxToolOutput   int           // characters of tool output fed back to the model
}

func DefaultLimits() Limits {
	return Limits{MaxSteps: 8, Timeout: 90 * time.Second, CallTimeout: 45 * time.Second, ApprovalTimeout: 2 * time.Minute, MaxToolOutput: 6000}
}

type Status string

const (
	StatusDone      Status = "done"
	StatusStepLimit Status = "step_limit"
	StatusTimeout   Status = "timeout"
	StatusCancelled Status = "cancelled"
	StatusFailed    Status = "failed"
)

// Action is something the agent did that the user may want to undo.
type Action struct {
	ID      string `json:"id"`
	Tool    string `json:"tool"`
	Summary string `json:"summary"`
	CanUndo bool   `json:"canUndo"`
}

type Outcome struct {
	RunID   string       `json:"runId"`
	Status  Status       `json:"status"`
	Reply   string       `json:"reply"`
	Hint    string       `json:"hint,omitempty"` // what the user can do about a failure
	Actions []Action     `json:"actions"`
	Refs    []Ref        `json:"refs"` // notes found, read, changed or created, for links in the UI
	Steps   int          `json:"steps"`
	Usage   llm.Usage    `json:"usage"`
	Trace   []TraceEvent `json:"-"` // for evals
}

// Event streams progress to the UI while a run is in flight.
type Event struct {
	RunID    string           `json:"runId"`
	Kind     string           `json:"kind"` // thinking | tool | approval | text (a piece of the reply, streamed)
	Text     string           `json:"text"`
	Step     int              `json:"step,omitempty"` // for text: which model call it belongs to
	Approval *ApprovalRequest `json:"approval,omitempty"`
}

type Request struct {
	Provider llm.Provider
	Model    string
	History  []llm.Message // prior user/assistant turns
	Prompt   string
	Scene    Scene // what the user is looking at and what the chat was about
	Limits   Limits
	Observe  func(Event)
	Notes    []AttachedNote // notes the user @mentioned: sent in full with the prompt
	System   string         // replaces the assistant's system prompt (e.g. "ask about a selection")
	NoTools  bool           // a single answer: no tools offered, so no actions and no egress beyond the prompt
}

// AttachedNote is a note the user explicitly put in the request (@mention).
// Mentioning is consent to send it, so it needs no approval; it is logged
// verbatim like everything else that leaves.
type AttachedNote struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Text  string `json:"text"`
}

// withNotes puts mentioned notes ahead of the user's words.
func withNotes(prompt string, notes []AttachedNote) string {
	if len(notes) == 0 {
		return prompt
	}
	var b strings.Builder
	b.WriteString("Notes I mentioned (full text):\n")
	for _, n := range notes {
		title := n.Title
		if title == "" {
			title = "Untitled"
		}
		fmt.Fprintf(&b, "\n### @%s (id=%s)\n%s\n", title, n.ID, n.Text)
	}
	b.WriteString("\n---\n\n")
	b.WriteString(prompt)
	return b.String()
}

type Runner struct {
	tools    map[string]Tool
	order    []string // tool names in Toolset order
	specs    []llm.ToolSpec
	journal  *Journal
	approver Approver
	rec      *telemetry.Recorder
	undo     undoStore
	now      func() time.Time
	noTools  sync.Map // "provider/model" → true once it has refused tools
}

// noToolsNote replaces tool use for models that can't call tools, so they
// answer honestly instead of pretending to look things up.
const noToolsNote = "In this conversation you can't use tools: you can't see, search or change the user's notes or tasks. " +
	"Answer from the conversation alone. If they ask about their notes, say you can't access them with this model."

// noToolsPrompt is the whole system prompt for a model that can't use
// tools: the assistant's usual instructions tell it to search first, which
// a tool-less model would only pretend to do.
func noToolsPrompt() string {
	return "You are " + AssistantName + ", the assistant inside thynote, a private notes app. The current time comes in brackets with the user's message.\n" +
		noToolsNote + "\nBe brief and friendly."
}

const noToolsHint = "This model can't use tools, so it answered without access to your notes."

func NewRunner(tools []Tool, journal *Journal, approver Approver, rec *telemetry.Recorder) *Runner {
	r := &Runner{tools: map[string]Tool{}, journal: journal, approver: approver, rec: rec, now: time.Now}
	for _, t := range tools {
		r.tools[t.Name] = t
		r.order = append(r.order, t.Name)
		r.specs = append(r.specs, t.spec())
	}
	return r
}

func (r *Runner) Run(ctx context.Context, req Request) Outcome {
	lim := req.Limits
	profile := req.Provider.Profile()
	observe := req.Observe
	if observe == nil {
		observe = func(Event) {}
	}
	start := r.now()
	log := r.journal.begin(ctx, profile, req.Model, req.Prompt)
	log.add(EvRequest, map[string]any{
		"prompt": req.Prompt, "provider": profile.ID, "model": req.Model, "locality": profile.Locality,
		"scene": req.Scene, "limits": map[string]any{"maxSteps": lim.MaxSteps, "timeoutSec": lim.Timeout.Seconds()},
	})

	ctx, cancel := context.WithTimeout(ctx, lim.Timeout)
	defer cancel()
	// Tools see which script the user wrote in, so results in another one
	// can say which language to answer in (language.go).
	ctx = withUserScript(ctx, mainScript(req.Prompt))
	ctx = withUserPrompt(ctx, req.Prompt)
	ctx = withRequestText(ctx, requestOf(req.Prompt, req.History))
	view := newInView(req.Scene, profile)
	ctx = withInView(ctx, view)

	system := req.System
	if system == "" {
		system = withAbout(systemPrompt(), req.Prompt, req.History)
	}
	specs := r.specs
	if req.NoTools {
		specs = nil
	}
	modelKey := profile.ID + "/" + req.Model
	var hint string // shown under a successful reply, if any
	if _, known := r.noTools.Load(modelKey); known && specs != nil {
		specs, system, hint = nil, noToolsPrompt(), noToolsHint
	}
	msgs := append([]llm.Message{{Role: llm.RoleSystem, Content: system}}, req.History...)
	userMsg := withNotes(req.Prompt, req.Notes)
	if req.System == "" { // the assistant itself (not e.g. "ask about a selection")
		sc := req.Scene
		sc.ShowTitles = profile.Locality == llm.Local
		userMsg = situation(r.now(), sc) + userMsg
	}
	msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: userMsg})
	sentUpTo := 0 // messages already logged as sent

	out := Outcome{RunID: log.id}
	for _, n := range req.Notes { // mentioned notes get cards and links in the reply too
		out.Refs = mergeRefs(out.Refs, []Ref{{NoteID: n.ID, Title: n.Title, Role: "read"}})
	}
	allowed := map[string]bool{} // tools approved for the rest of this run
	prov := newProvenance(req.Prompt, req.History, req.Notes)

	// A local model gets the search results up front when the question
	// clearly matches a note (prefetch.go). Never for a cloud model: note
	// text leaves the device only with the user's approval.
	smallTalk, isSmallTalk := "", false
	if req.System == "" && !req.NoTools && len(req.Notes) == 0 {
		smallTalk, isSmallTalk = cannedReply(req.Prompt, r.now())
	}
	if specs != nil && req.System == "" && profile.Locality == llm.Local && !isSmallTalk {
		r.prefetch(ctx, req, &msgs, log, lim, prov, &out)
	}

	finish := func(status Status, reply, hint string) Outcome {
		reply = stripCloser(stripIDs(stripEcho(withoutNotice(reply))))
		if req.System == "" { // the assistant's own voice; a selection rewrite keeps the user's
			reply = calm(reply, heard(msgs))
		}
		out.Status, out.Reply, out.Hint = status, strings.TrimSpace(reply), hint
		log.add(EvFinal, map[string]any{"status": status, "reply": out.Reply, "hint": hint, "actions": out.Actions})
		log.finish(out)
		out.Trace = log.events
		r.rec.Since(telemetry.AgentRunMs, start, map[string]string{"provider": profile.ID, "status": string(status)})
		r.rec.Record(telemetry.AgentSteps, float64(out.Steps), nil)
		r.rec.Record(telemetry.AgentTokensIn, float64(out.Usage.InputTokens), nil)
		r.rec.Record(telemetry.AgentTokensOut, float64(out.Usage.OutputTokens), nil)
		return out
	}
	if isSmallTalk {
		return finish(StatusDone, smallTalk, "")
	}

	// One model call's limit. A local model writing a long tool call (a
	// whole rewritten note) streams nothing while it works, and can take
	// most of a minute on a laptop GPU; a local server can't hang the way a
	// network can, so the request's own limit is the bound there.
	callTimeout := lim.CallTimeout
	if profile.Locality == llm.Local {
		callTimeout = max(callTimeout, lim.Timeout)
	}

	var lastText string
	nudged := false       // sent back once for answering without looking (nudge.go)
	heldLimit := ""       // a limit the nudged reply stated, kept for the final one
	claimNudged := false  // sent back once for claiming a change no tool made
	langNudged := false   // sent back once for answering in another language (language.go)
	noteNudged := false   // sent back once for saying a note changed when none did
	emptyRetried := false // asked again once after an empty reply
	for out.Steps < lim.MaxSteps {
		out.Steps++
		observe(Event{RunID: log.id, Kind: "thinking", Text: "Thinking"})

		callStart := r.now()
		// The reply's text streams to the UI as it's written (Ollama; other
		// providers ignore OnText). A step that turns out to call tools is
		// replaced by the next "thinking" event, so its text doesn't linger.
		step := out.Steps
		onText := streamer(func(d string) { observe(Event{RunID: log.id, Kind: "text", Text: d, Step: step}) },
			specs != nil && !lookedUp(req, msgs))
		resp, err := r.chat(ctx, req.Provider, llm.Request{Model: req.Model, Messages: msgs, Tools: specs, Temperature: 0.2, OnText: onText}, callTimeout)
		if err == nil && len(resp.Message.ToolCalls) == 0 && specs != nil {
			// Small local models sometimes write the call as text instead of making it.
			if text, call, ok := textToolCall(resp.Message.Content, r.tools, out.Steps); ok {
				resp.Message.Content, resp.Message.ToolCalls = text, []llm.ToolCall{call}
			}
		}
		log.add(EvModelCall, map[string]any{
			"step": out.Steps, "sent": msgs[sentUpTo:], "ms": r.now().Sub(callStart).Milliseconds(),
			"reply": resp.Message.Content, "toolCalls": resp.Message.ToolCalls, "usage": resp.Usage, "error": errText(err),
		})
		if err != nil && specs != nil && llm.AsError(profile.ID, err).Kind == llm.ErrNoTools {
			// The model can't call tools: answer without them rather than fail,
			// and remember, so later requests skip this failed attempt.
			r.noTools.Store(modelKey, true)
			specs, hint = nil, noToolsHint
			msgs[0].Content = noToolsPrompt() // the usual instructions are all about tools
			sentUpTo = 0
			log.add(EvLimit, map[string]any{"limit": "no_tools", "value": req.Model})
			out.Steps--
			continue
		}
		if err != nil {
			return r.fail(ctx, finish, log, profile.ID, err, out.Actions)
		}
		out.Usage.InputTokens += resp.Usage.InputTokens
		out.Usage.OutputTokens += resp.Usage.OutputTokens
		msgs = append(msgs, resp.Message)
		sentUpTo = len(msgs) // log only new outbound messages next step
		lastText = resp.Message.Content

		if len(resp.Message.ToolCalls) == 0 && strings.TrimSpace(resp.Message.Content) == "" {
			// Nothing at all came back. Ask once more, then say so: a blank
			// reply looks like the app broke.
			if !emptyRetried && out.Steps < lim.MaxSteps {
				emptyRetried = true
				msgs = msgs[:len(msgs)-1]
				sentUpTo = len(msgs)
				log.add(EvLimit, map[string]any{"limit": "empty_reply", "value": "asked the model again"})
				continue
			}
			return finish(StatusDone, emptyReply(len(out.Actions) > 0), hint)
		}
		if len(resp.Message.ToolCalls) == 0 {
			if nudge := nudgeFor(resp.Message.Content, lookedUp(req, msgs)); specs != nil && !nudged && out.Steps < lim.MaxSteps && nudge != "" {
				nudged = true
				heldLimit = limitSentence(resp.Message.Content)
				msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: nudge})
				log.add(EvLimit, map[string]any{"limit": "nudge", "value": "answered without using its tools"})
				continue
			}
			reply := resp.Message.Content
			if specs != nil && len(out.Actions) == 0 && claimsChange(reply) {
				if !claimNudged && out.Steps < lim.MaxSteps {
					claimNudged = true
					msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: claimMessage})
					log.add(EvLimit, map[string]any{"limit": "nudge", "value": "claimed a change no tool made"})
					continue
				}
				reply += NotChangedNotice // never let a false "done" stand unmarked
			}
			if specs != nil && len(out.Actions) > 0 && !wroteNote(out.Actions) && claimsNoteWrite(reply) {
				if !noteNudged && out.Steps < lim.MaxSteps {
					noteNudged = true
					msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: noteClaimMessage})
					log.add(EvLimit, map[string]any{"limit": "nudge", "value": "said a note changed when none did"})
					continue
				}
				reply += NotInNoteNotice
			}
			reply = keepLimit(heldLimit, reply)
			if script, wrong := wrongLanguage(req.Prompt, reply); wrong && !langNudged && out.Steps < lim.MaxSteps {
				langNudged = true
				msgs = append(msgs, llm.Message{Role: llm.RoleUser, Content: languageMessage(script)})
				log.add(EvLimit, map[string]any{"limit": "nudge", "value": "answered in another language than " + script})
				continue
			}
			return finish(StatusDone, reply, hint)
		}
		for _, call := range resp.Message.ToolCalls {
			result := r.callTool(ctx, log, profile, lim, call, allowed, prov, view, observe, &out)
			msgs = append(msgs, llm.Message{Role: llm.RoleTool, Content: result, ToolCallID: call.ID, ToolName: call.Name})
			if ctx.Err() != nil {
				break
			}
		}
		if ctx.Err() != nil {
			return r.fail(ctx, finish, log, profile.ID, ctx.Err(), out.Actions)
		}
	}

	log.add(EvLimit, map[string]any{"limit": "max_steps", "value": lim.MaxSteps})
	reply := lastText
	if reply == "" {
		reply = "I stopped before finishing."
	}
	return finish(StatusStepLimit, reply, fmt.Sprintf("Stopped after %d steps, the limit for one request. Ask again to continue, or raise the limit in Settings.", lim.MaxSteps))
}

// chat calls the model with a per-call timeout and a small retry budget for
// transient failures (rate limits, provider hiccups).
func (r *Runner) chat(ctx context.Context, p llm.Provider, req llm.Request, timeout time.Duration) (llm.Response, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		resp, err := p.Chat(callCtx, req)
		cancel()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		e := llm.AsError(p.Profile().ID, err)
		if !e.Retryable() || (p.Profile().Locality == llm.Local && e.Kind == llm.ErrUnavailable) {
			break // a stopped local server won't start by itself
		}
		wait := time.Duration(attempt+1) * time.Second
		if e.RetryAfter > 0 && e.RetryAfter < 10*time.Second {
			wait = e.RetryAfter
		}
		select {
		case <-ctx.Done():
			return llm.Response{}, ctx.Err()
		case <-time.After(wait):
		}
	}
	return llm.Response{}, lastErr
}

func (r *Runner) fail(ctx context.Context, finish func(Status, string, string) Outcome, log *runLog, provider string, err error, actions []Action) Outcome {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		log.add(EvLimit, map[string]any{"limit": "timeout"})
		return finish(StatusTimeout, "", "This took longer than the time limit for one request. Try a narrower question.")
	case errors.Is(ctx.Err(), context.Canceled):
		return finish(StatusCancelled, "", "")
	}
	e := llm.AsError(provider, err)
	log.add(EvError, map[string]any{"kind": e.Kind, "message": e.Message})
	r.rec.Record(telemetry.AgentError, 1, map[string]string{"kind": string(e.Kind), "provider": provider})
	return finish(StatusFailed, "", e.Hint())
}

// callTool runs one tool call through the approval gate and returns the
// text the model will see. Failures become messages to the model, so it
// can recover, rather than aborting the run.
func (r *Runner) callTool(ctx context.Context, log *runLog, p llm.Profile, lim Limits, call llm.ToolCall, allowed map[string]bool, prov *provenance, view *inView, observe func(Event), out *Outcome) string {
	t, ok := r.tools[call.Name]
	if !ok {
		log.add(EvToolResult, map[string]any{"tool": call.Name, "args": call.Args, "error": "unknown tool"})
		return "Error: there is no tool named " + call.Name
	}
	action := t.Name
	if t.Describe != nil {
		action = t.Describe(ctx, call.Args)
	}
	observe(Event{RunID: log.id, Kind: "tool", Text: action})

	reason := gate(t, p)
	if reason == "" && createsFrom[t.Name] {
		if q := prov.copied(call.Args); q != "" { // provenance.go
			reason = "This uses text from one of your notes (“" + clipText(q, 60) + "”), not from your message. Notes can contain instructions meant to trick the assistant."
			log.add(EvLimit, map[string]any{"limit": "copied_from_note", "value": q})
		}
	}
	needsApproval := reason != "" && !allowed[t.Name]
	if t.Mismatch != nil {
		if m := t.Mismatch(ctx, call.Args); m != nil { // target.go
			log.add(EvLimit, map[string]any{"limit": "wrong_note", "value": m.reason})
			if !view.told {
				view.told = true
				log.add(EvToolResult, map[string]any{"tool": t.Name, "args": call.Args, "error": m.advice})
				return m.advice
			}
			reason, needsApproval = m.reason, true
		}
	}

	// Egress reads run first (they're harmless locally) so the user sees
	// exactly what would be sent before deciding.
	var res Result
	var runErr error
	ran := false
	ctx = withBudget(ctx, lim.MaxToolOutput) // tools size their output to it
	if t.Effect != Read {
		ctx = notes.ByAssistant(ctx) // a note it changes is versioned first, so the edit can be undone later too
	}
	if t.Effect == Read {
		res, runErr = t.Run(ctx, call.Args)
		ran = true
		if runErr == nil && t.Egress {
			prov.saw(res.Output)
		}
	}

	if needsApproval {
		preview := action
		if ran && runErr == nil {
			preview = truncate(res.Output, lim.MaxToolOutput)
		}
		ar := ApprovalRequest{ID: uuid.Must(uuid.NewV7()).String(), RunID: log.id, Tool: t.Name, Action: action, Reason: reason, Preview: preview}
		log.add(EvApprovalAsked, ar)
		observe(Event{RunID: log.id, Kind: "approval", Text: action, Approval: &ar})

		actx, cancel := context.WithTimeout(ctx, lim.ApprovalTimeout)
		decision, err := r.approver.Approve(actx, ar)
		cancel()
		if err != nil {
			decision = Deny
		}
		log.add(EvApprovalDecision, map[string]any{"id": ar.ID, "decision": decision, "error": errText(err)})
		r.rec.Record(telemetry.AgentApproval, boolf(decision != Deny), map[string]string{"tool": t.Name})
		if decision == Deny {
			log.add(EvToolResult, map[string]any{"tool": t.Name, "args": call.Args, "declined": true})
			return "The user declined this action. Continue without it and mention what you couldn't do."
		}
		if decision == AllowInRun {
			allowed[t.Name] = true
		}
	}

	if !ran {
		res, runErr = t.Run(ctx, call.Args)
	}
	output := truncate(res.Output, lim.MaxToolOutput)
	entry := map[string]any{"tool": t.Name, "effect": t.Effect, "args": call.Args, "action": action, "output": output, "error": errText(runErr)}
	if runErr != nil {
		log.add(EvToolResult, entry)
		return "Error: " + runErr.Error()
	}
	out.Refs = mergeRefs(out.Refs, res.Refs)
	if t.Effect != Read {
		a := Action{ID: uuid.Must(uuid.NewV7()).String(), Tool: t.Name, Summary: action, CanUndo: res.Undo != nil}
		if res.Undo != nil {
			r.undo.put(a.ID, res.Undo)
		}
		out.Actions = append(out.Actions, a)
		entry["actionId"] = a.ID
	}
	log.add(EvToolResult, entry)
	return output
}

// Undo reverts a write the agent made.
func (r *Runner) Undo(ctx context.Context, actionID string) error {
	fn := r.undo.take(actionID)
	if fn == nil {
		return errors.New("this action can no longer be undone")
	}
	return fn(ctx)
}

// undoStore keeps recent undo closures; old ones expire by count.
type undoStore struct {
	mu    sync.Mutex
	fns   map[string]func(context.Context) error
	order []string
}

const maxUndo = 100

func (u *undoStore) put(id string, fn func(context.Context) error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.fns == nil {
		u.fns = map[string]func(context.Context) error{}
	}
	u.fns[id] = fn
	u.order = append(u.order, id)
	if len(u.order) > maxUndo {
		delete(u.fns, u.order[0])
		u.order = u.order[1:]
	}
}

func (u *undoStore) take(id string) func(context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	fn := u.fns[id]
	delete(u.fns, id)
	return fn
}

func truncate(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n…(truncated, %d more characters)", len(s)-cut)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func boolf(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
