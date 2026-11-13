package app

import (
	"fmt"

	"thynote/internal/localai"
)

// LocalAPI manages local models. Download progress arrives as
// "localai:pull" events.
type LocalAPI struct{ a *App }

func (l *LocalAPI) Status() localai.Status { return l.a.local.Status(l.a.ctx) }

func (l *LocalAPI) Installed() ([]localai.Model, error) { return l.a.local.Installed(l.a.ctx) }

func (l *LocalAPI) Running() ([]localai.Loaded, error) { return l.a.local.Running(l.a.ctx) }

func (l *LocalAPI) Catalog() []localai.Suggestion { return localai.Catalog }

func (l *LocalAPI) Pull(name string)       { l.a.local.Pull(name) }
func (l *LocalAPI) CancelPull(name string) { l.a.local.CancelPull(name) }

func (l *LocalAPI) Unload(name string) error { return l.a.local.Unload(l.a.ctx, name) }

func (l *LocalAPI) Delete(name string) error { return l.a.local.Delete(l.a.ctx, name) }

func (l *LocalAPI) Start() error {
	if err := l.a.local.Ensure(l.a.ctx); err != nil {
		return err
	}
	go l.a.indexer.Reload(l.a.ctx)
	return nil
}

func (l *LocalAPI) Stop() error { return l.a.local.Stop(l.a.ctx) }

// Computer is what this machine can run: its hardware, how each local model
// is expected to fit at the current context size, and a plain recommendation.
type Computer struct {
	localai.Hardware
	Context int                    `json:"context"` // the assistant's context window, tokens
	Fits    map[string]localai.Fit `json:"fits"`    // by model name: installed and suggested
	Advice  string                 `json:"advice"`
}

func (l *LocalAPI) Computer() Computer {
	cfg := l.a.config()
	c := Computer{Hardware: localai.DetectHardware(l.a.ctx), Context: cfg.LocalContext, Fits: map[string]localai.Fit{}}
	for _, s := range localai.Catalog {
		c.Fits[s.Name] = localai.Estimate(c.Hardware, localai.ParseSize(s.Size), c.Context)
	}
	if installed, err := l.a.local.Installed(l.a.ctx); err == nil {
		for _, m := range installed {
			c.Fits[m.Name] = localai.Estimate(c.Hardware, m.Size, c.Context)
		}
	}
	c.Advice = advise(c)
	return c
}

// advise recommends an assistant model, using what the evals showed:
// qwen3:8b passed 33/33, llama3.2 22/33 (docs/ARCHITECTURE.md, Evals).
func advise(c Computer) string {
	best, small := c.Fits["qwen3:8b"], c.Fits["llama3.2"]
	switch {
	case best.Level == "gpu":
		return "qwen3:8b runs fully on your graphics card: the best local assistant in our tests, and quick here."
	case best.Level == "split" && best.GPUShare >= 0.6:
		msg := fmt.Sprintf("qwen3:8b mostly fits on your graphics card (about %d%%): the best local assistant in our tests, a little slower.", int(best.GPUShare*100))
		if small.Level == "gpu" {
			msg += " llama3.2 fits fully and is faster, but it's less reliable when the assistant has to do things."
		}
		if c.Context > 4096 {
			msg += " A 4K context window (Settings) would leave more of it on the GPU."
		}
		return msg
	case small.Level == "gpu" || small.Level == "split":
		return "llama3.2 is the comfortable choice here; bigger models like qwen3:8b will be slow. For a smarter assistant, a free cloud model (Groq, Gemini) will feel much better on this computer."
	case small.Level == "cpu":
		return "No usable graphics card was found, so local models run on the processor and will be slow. A free cloud model (Groq, Gemini) will feel much better."
	}
	return "This computer is short on memory for local models. A free cloud model (Groq, Gemini) is the better choice."
}

// SpeedTest runs a short answer with a model and reports how fast it was.
func (l *LocalAPI) SpeedTest(model string) (localai.Speed, error) {
	if err := l.a.local.Ensure(l.a.ctx); err != nil {
		return localai.Speed{}, err
	}
	return l.a.local.SpeedTest(l.a.ctx, model, l.a.config().LocalContext)
}

// FastStatus says whether Ollama runs with the faster settings (flash
// attention, 8-bit context cache). Ollama started by thynote always has
// them; one started outside (its tray app) only if they're saved in the
// user's environment, and only after it restarts.
type FastStatus struct {
	StartedByUs bool `json:"startedByUs"`
	Saved       bool `json:"saved"`
}

func (l *LocalAPI) Fast() FastStatus {
	return FastStatus{StartedByUs: l.a.local.Status(l.a.ctx).StartedByUs, Saved: localai.FastSettingsSaved()}
}

// SaveFast stores the faster settings in the user's environment, for an
// Ollama started outside thynote. It needs restarting to pick them up.
func (l *LocalAPI) SaveFast() error { return localai.SaveFastSettings() }
