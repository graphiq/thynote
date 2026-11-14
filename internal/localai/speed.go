package localai

import (
	"context"
	"time"

	"thynote/internal/llm"
	"thynote/internal/llm/ollama"
)

// Speed is a measured run of a model on this computer.
type Speed struct {
	TokensPerSec float64 `json:"tokensPerSec"` // writing speed (a token is about ¾ of a word)
	LoadSec      float64 `json:"loadSec"`      // loading into memory, if it wasn't loaded
	GPUShare     float64 `json:"gpuShare"`     // share of the model on the GPU, 0–1
	Label        string  `json:"label"`        // Fast | Comfortable | Slow | Very slow
	Detail       string  `json:"detail"`
}

// SpeedTimeout covers a cold load (slow the first time) plus a short answer.
const SpeedTimeout = 4 * time.Minute

// SpeedTest writes a short answer with the model, at the context size the
// assistant uses, and reports how fast it went. About 5–30 seconds.
func (m *Manager) SpeedTest(ctx context.Context, model string, ctxTokens int) (Speed, error) {
	ctx, cancel := context.WithTimeout(ctx, SpeedTimeout)
	defer cancel()
	body := map[string]any{
		"model":  model,
		"prompt": "In about sixty words, explain why the sky is blue.",
		"stream": false,
		"options": map[string]any{
			"num_predict": 96, // enough to measure, short enough to be quick
			"num_ctx":     ctxTokens,
			"temperature": 0,
		},
	}
	if ollama.Thinks(model) {
		body["think"] = false // measure answering speed, as the assistant uses it
	}
	var out struct {
		EvalCount    int   `json:"eval_count"`
		EvalDuration int64 `json:"eval_duration"` // nanoseconds
		LoadDuration int64 `json:"load_duration"`
	}
	if err := llm.PostJSON(ctx, "ollama", m.url("/api/generate"), m.headers(), body, &out); err != nil {
		return Speed{}, err
	}
	s := Speed{LoadSec: float64(out.LoadDuration) / 1e9}
	if out.EvalDuration > 0 {
		s.TokensPerSec = float64(out.EvalCount) / (float64(out.EvalDuration) / 1e9)
	}
	if running, err := m.Running(ctx); err == nil {
		for _, r := range running {
			if sameModel(r.Name, model) && r.Size > 0 {
				s.GPUShare = float64(r.SizeVRAM) / float64(r.Size)
			}
		}
	}
	s.Label, s.Detail = speedLabel(s.TokensPerSec)
	return s, nil
}

// speedLabel turns a writing speed into what it feels like. Reading speed is
// roughly 4–5 words a second, about 6 tokens.
func speedLabel(tps float64) (string, string) {
	switch {
	case tps >= 25:
		return "Fast", "Writes faster than you read. Good for the assistant."
	case tps >= 10:
		return "Comfortable", "About as fast as you read. Fine for the assistant."
	case tps >= 5:
		return "Slow", "Slower than you read. The assistant takes a while, especially for requests with several steps."
	default:
		return "Very slow", "Much slower than reading. Expect long waits; a smaller model would feel better."
	}
}
