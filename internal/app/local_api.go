package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"thynote/internal/llm"
	"thynote/internal/llm/ollama"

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
	Remote  bool                   `json:"remote"`  // models run on another machine; these numbers are this one's
	Context int                    `json:"context"` // the assistant's context window, tokens
	Fits    map[string]localai.Fit `json:"fits"`    // by model name: installed and suggested
	Advice  string                 `json:"advice"`
}

func (l *LocalAPI) Computer() Computer {
	cfg := l.a.config()
	c := Computer{Hardware: localai.DetectHardware(l.a.ctx), Context: cfg.LocalContext, Fits: map[string]localai.Fit{}}
	if l.a.local.Remote() {
		// This computer's hardware says nothing about how the server runs them.
		c.Remote = true
		c.Advice = "Models run on your Ollama server at " + ollama.HostOf(cfg.OllamaURL) + ", so speed and fit depend on that machine. Test a model below for its real speed."
		return c
	}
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
	Remote      bool `json:"remote"` // the settings apply to an Ollama on this computer only
}

func (l *LocalAPI) Fast() FastStatus {
	st := l.a.local.Status(l.a.ctx)
	return FastStatus{StartedByUs: st.StartedByUs, Saved: localai.FastSettingsSaved(), Remote: st.Remote}
}

// ServerCheck is what CheckServer found at an address.
type ServerCheck struct {
	URL       string `json:"url"` // the address as it will be saved
	Reachable bool   `json:"reachable"`
	Version   string `json:"version"`
	Models    int    `json:"models"`
	Where     string `json:"where"`     // this-computer | local-network | internet
	Encrypted bool   `json:"encrypted"` // https, or a Tailscale address
	Error     string `json:"error"`
}

// CheckServer tries an Ollama address before it's saved, with the stored
// server key: is something there, which version, how many models.
func (l *LocalAPI) CheckServer(address string) ServerCheck {
	url, err := ollama.NormalizeURL(address)
	if err != nil {
		return ServerCheck{Error: err.Error()}
	}
	c := ServerCheck{URL: url, Where: string(ollama.Locate(url)), Encrypted: ollama.Encrypted(url)}
	key, _ := l.a.secrets.Get("ollama")
	ctx, cancel := context.WithTimeout(l.a.ctx, 6*time.Second)
	defer cancel()
	var v struct {
		Version string `json:"version"`
	}
	if err := llm.DoJSON(ctx, "ollama", http.MethodGet, url+"/api/version", ollama.AuthHeaders(key), nil, &v); err != nil {
		c.Error = serverProblem(err, url)
		return c
	}
	c.Reachable, c.Version = true, v.Version
	p := ollama.New(url, "", false)
	p.SetToken(key)
	if models, err := p.Models(ctx); err == nil {
		c.Models = len(models)
	}
	return c
}

// serverProblem says why an address didn't answer, in terms of what to fix.
func serverProblem(err error, url string) string {
	e := llm.AsError("ollama", err)
	switch {
	case e.Kind == llm.ErrAuth:
		return "The server refused the request: it wants a key. Add the key it expects below."
	case e.Kind == llm.ErrNoModel: // a 404: no /api/version there
		return "Something answered, but it isn't Ollama. Check the address and port."
	case strings.HasPrefix(e.Message, "HTTP "):
		return "The server answered with an error: " + e.Message
	case ollama.Locate(url) == ollama.ThisComputer:
		return "Nothing answered. Ollama isn't running on this computer."
	}
	return "Nothing answered at " + ollama.HostOf(url) + ". Check that the machine is on and reachable, and that Ollama there was started with OLLAMA_HOST=0.0.0.0 so other devices can connect."
}

// SaveFast stores the faster settings in the user's environment, for an
// Ollama started outside thynote. It needs restarting to pick them up.
func (l *LocalAPI) SaveFast() error { return localai.SaveFastSettings() }
