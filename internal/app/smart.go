package app

import (
	"context"
	"sync"
	"time"

	"thynote/internal/llm"
	"thynote/internal/providers"
	"thynote/internal/settings"
	"thynote/internal/telemetry"
)

// Smarter task extraction runs after the user pauses on a note, never per
// keystroke, and one scan at a time.
const (
	smartPause   = 10 * time.Second
	smartTimeout = 3 * time.Minute // includes loading a cold local model
)

// SmartStatus is shown in Settings so the trade-off stays visible.
type SmartStatus struct {
	Mode      string `json:"mode"`
	Model     string `json:"model"`
	LastRun   int64  `json:"lastRun"`
	LastError string `json:"lastError"`
	Checks    int    `json:"checks"` // this session
	Found     int    `json:"found"`  // this session
	TokensIn  int    `json:"tokensIn"`
	TokensOut int    `json:"tokensOut"`
}

type smartRunner struct {
	mu      sync.Mutex
	timers  map[string]*time.Timer
	running sync.Mutex
	status  SmartStatus
}

// queueSmartScan (re)starts a note's pause timer.
func (a *App) queueSmartScan(noteID string) {
	if a.config().SmartTasks == "off" {
		return
	}
	s := &a.smart
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timers == nil {
		s.timers = map[string]*time.Timer{}
	}
	if t := s.timers[noteID]; t != nil {
		t.Stop()
	}
	s.timers[noteID] = time.AfterFunc(smartPause, func() { a.runSmartScan(noteID) })
}

func (a *App) runSmartScan(noteID string) {
	s := &a.smart
	s.mu.Lock()
	delete(s.timers, noteID)
	s.mu.Unlock()

	cfg := a.config()
	if cfg.SmartTasks == "off" || a.ctx == nil {
		return
	}
	s.running.Lock()
	defer s.running.Unlock()

	ctx, cancel := context.WithTimeout(a.ctx, smartTimeout)
	defer cancel()
	_, plain, err := a.notes.Plain(ctx, noteID)
	if err != nil {
		return // deleted meanwhile
	}
	p, model, err := a.modelFor(ctx, cfg, cfg.SmartTasks)
	if err == nil {
		var res smartResult
		res, err = a.scan(ctx, p, model, noteID, plain)
		s.record(cfg.SmartTasks, model, res, err)
		if res.added > 0 {
			a.emit("tasks:changed", noteID)
		}
		return
	}
	s.record(cfg.SmartTasks, model, smartResult{}, err)
}

type smartResult struct {
	sent, added int
	usage       llm.Usage
}

func (a *App) scan(ctx context.Context, p llm.Provider, model, noteID, plain string) (smartResult, error) {
	res, err := a.scanner.Scan(ctx, p, model, noteID, plain)
	out := smartResult{sent: res.Sent, added: res.Added, usage: res.Usage}
	if res.Sent > 0 {
		attrs := map[string]string{"locality": string(p.Profile().Locality)}
		a.rec.Record(telemetry.SmartTokensIn, float64(res.Usage.InputTokens), attrs)
		a.rec.Record(telemetry.SmartTokensOut, float64(res.Usage.OutputTokens), nil)
		a.rec.Record(telemetry.SmartFound, float64(res.Added), nil)
	}
	return out, err
}

func (s *smartRunner) record(mode, model string, res smartResult, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := &s.status
	st.Mode, st.Model, st.LastRun, st.LastError = mode, model, time.Now().UnixMilli(), errText(err)
	if res.sent > 0 {
		st.Checks++
		st.Found += res.added
		st.TokensIn += res.usage.InputTokens
		st.TokensOut += res.usage.OutputTokens
	}
}

func (s *smartRunner) snapshot() SmartStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// modelFor picks the model a smart feature uses: "local" is the Ollama
// model chosen in Settings (started and loaded if needed), "assistant" is
// whatever the assistant uses, cloud included.
func (a *App) modelFor(ctx context.Context, cfg settings.Settings, choice string) (llm.Provider, string, error) {
	if choice == "local" {
		p, err := providers.New("ollama", cfg, a.secrets)
		if err != nil {
			return nil, "", err
		}
		a.ensureOllama(ctx)
		a.local.Preload(ctx, cfg.LocalModel, cfg.LocalContext)
		return p, cfg.LocalModel, nil
	}
	p, err := providers.New(cfg.ChatProvider, cfg, a.secrets)
	if err == nil && cfg.ChatProvider == "ollama" {
		a.ensureOllama(ctx)
		a.local.Preload(ctx, cfg.ChatModel, cfg.LocalContext)
	}
	return p, cfg.ChatModel, err
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return llm.AsError("", err).Hint()
}
