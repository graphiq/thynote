// Package localai manages the local Ollama runtime: starting it when
// needed, downloading and removing models, showing what's loaded in
// memory, and shutting down cleanly.
//
// Lifecycle rules:
//   - Ollama already running (the user started it, or its tray app did):
//     use it, never stop it. On exit, only unload the models thynote uses.
//   - Not running and auto-manage is on: start `ollama serve` hidden, bound
//     to thynote's lifetime (a job object on Windows), so even a crash
//     can't leave it holding memory. On exit, unload models first so
//     runners exit cleanly, then stop the server.
package localai

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"thynote/internal/llm"
	"thynote/internal/llm/ollama"
)

type Status struct {
	Reachable   bool   `json:"reachable"`
	Version     string `json:"version"`
	Binary      string `json:"binary"` // "" when Ollama isn't installed
	StartedByUs bool   `json:"startedByUs"`
	Starting    bool   `json:"starting"`
	Remote      bool   `json:"remote"` // Ollama is set up on another machine
	Host        string `json:"host"`   // where: "localhost:11434", "192.168.1.20:11434"
}

type Model struct {
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	ModifiedAt   string `json:"modifiedAt"`
	Family       string `json:"family"`
	Parameters   string `json:"parameters"`
	Quantization string `json:"quantization"`
}

// Loaded is a model currently held in memory.
type Loaded struct {
	Name      string `json:"name"`
	Size      int64  `json:"size"`     // total memory
	SizeVRAM  int64  `json:"sizeVram"` // part of it on the GPU
	ExpiresAt int64  `json:"expiresAt"`
}

// Progress is streamed while a model downloads.
type Progress struct {
	Model     string `json:"model"`
	Status    string `json:"status"`
	Completed int64  `json:"completed"`
	Total     int64  `json:"total"`
	Done      bool   `json:"done"`
	Error     string `json:"error,omitempty"`
}

type Manager struct {
	baseURL    func() string
	Token      func() string // the server key, for a remote Ollama behind a proxy; nil for none
	onProgress func(Progress)

	mu       sync.Mutex
	cmd      *exec.Cmd
	job      io.Closer
	starting bool
	pulls    map[string]context.CancelFunc
}

func New(baseURL func() string, onProgress func(Progress)) *Manager {
	return &Manager{baseURL: baseURL, onProgress: onProgress, pulls: map[string]context.CancelFunc{}}
}

func (m *Manager) url(path string) string { return strings.TrimRight(m.baseURL(), "/") + path }

// headers carry the server key, if the user set one (Token).
func (m *Manager) headers() map[string]string {
	if m.Token == nil {
		return nil
	}
	return ollama.AuthHeaders(m.Token())
}

// Remote reports whether Ollama is set up on another machine, which
// thynote can use but not start, stop or measure.
func (m *Manager) Remote() bool { return ollama.Locate(m.baseURL()) != ollama.ThisComputer }

func (m *Manager) get(ctx context.Context, path string, out any) error {
	return llm.DoJSON(ctx, "ollama", http.MethodGet, m.url(path), m.headers(), nil, out)
}

func (m *Manager) Status(ctx context.Context) Status {
	m.mu.Lock()
	s := Status{StartedByUs: m.cmd != nil, Starting: m.starting, Remote: m.Remote(), Host: ollama.HostOf(m.baseURL())}
	m.mu.Unlock()
	s.Binary = findBinary()
	wait := 1500 * time.Millisecond
	if s.Remote {
		wait = 4 * time.Second // another machine, maybe across the internet
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var v struct {
		Version string `json:"version"`
	}
	if m.get(ctx, "/api/version", &v) == nil {
		s.Reachable, s.Version = true, v.Version
	}
	return s
}

func (m *Manager) reachable(ctx context.Context) bool {
	wait := time.Second
	if m.Remote() {
		wait = 4 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	return m.get(ctx, "/api/version", nil) == nil
}

// Ensure starts Ollama if it isn't running and is installed. An Ollama on
// another machine can't be started from here, only reached.
func (m *Manager) Ensure(ctx context.Context) error {
	if m.reachable(ctx) {
		return nil
	}
	if m.Remote() {
		return fmt.Errorf("can't reach the Ollama server at %s. Check that the machine is on, that Ollama runs there with OLLAMA_HOST=0.0.0.0 so other devices can connect, and that the address is right", ollama.HostOf(m.baseURL()))
	}
	bin := findBinary()
	if bin == "" {
		return errors.New("Ollama isn't installed. Get it from ollama.com")
	}
	m.mu.Lock()
	if m.starting || m.cmd != nil {
		m.mu.Unlock()
		return m.waitReachable(ctx)
	}
	m.starting = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.starting = false
		m.mu.Unlock()
	}()

	cmd := exec.Command(bin, "serve")
	configure(cmd)
	cmd.Env = FastEnv(os.Environ())
	if err := cmd.Start(); err != nil {
		return err
	}
	job, err := bindToProcess(cmd.Process)
	if err != nil {
		job = nil // still usable; shutdown falls back to killing the process
	}
	m.mu.Lock()
	m.cmd, m.job = cmd, job
	m.mu.Unlock()
	go func() {
		cmd.Wait()
		m.mu.Lock()
		if m.cmd == cmd {
			m.cmd, m.job = nil, nil
		}
		m.mu.Unlock()
	}()
	return m.waitReachable(ctx)
}

func (m *Manager) waitReachable(ctx context.Context) error {
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if m.reachable(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
	}
	return errors.New("Ollama didn't start in time")
}

func (m *Manager) Installed(ctx context.Context) ([]Model, error) {
	var out struct {
		Models []struct {
			Name       string `json:"name"`
			Size       int64  `json:"size"`
			ModifiedAt string `json:"modified_at"`
			Details    struct {
				Family            string `json:"family"`
				ParameterSize     string `json:"parameter_size"`
				QuantizationLevel string `json:"quantization_level"`
			} `json:"details"`
		} `json:"models"`
	}
	if err := m.get(ctx, "/api/tags", &out); err != nil {
		return nil, err
	}
	models := make([]Model, len(out.Models))
	for i, x := range out.Models {
		models[i] = Model{
			Name: strings.TrimSuffix(x.Name, ":latest"), Size: x.Size, ModifiedAt: x.ModifiedAt,
			Family: x.Details.Family, Parameters: x.Details.ParameterSize, Quantization: x.Details.QuantizationLevel,
		}
	}
	return models, nil
}

func (m *Manager) Running(ctx context.Context) ([]Loaded, error) {
	var out struct {
		Models []struct {
			Name      string    `json:"name"`
			Size      int64     `json:"size"`
			SizeVRAM  int64     `json:"size_vram"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"models"`
	}
	if err := m.get(ctx, "/api/ps", &out); err != nil {
		return nil, err
	}
	loaded := make([]Loaded, len(out.Models))
	for i, x := range out.Models {
		loaded[i] = Loaded{Name: strings.TrimSuffix(x.Name, ":latest"), Size: x.Size, SizeVRAM: x.SizeVRAM, ExpiresAt: x.ExpiresAt.UnixMilli()}
	}
	return loaded, nil
}

// Pull downloads a model in the background, streaming Progress events.
func (m *Manager) Pull(name string) {
	name = strings.TrimSpace(name)
	m.mu.Lock()
	if _, busy := m.pulls[name]; busy || name == "" {
		m.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.pulls[name] = cancel
	m.mu.Unlock()

	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.pulls, name)
			m.mu.Unlock()
			cancel()
		}()
		err := m.pull(ctx, name)
		final := Progress{Model: name, Done: true, Status: "done"}
		if err != nil {
			final.Status, final.Error = "failed", err.Error()
			if errors.Is(err, context.Canceled) {
				final.Status, final.Error = "cancelled", ""
			}
		}
		m.onProgress(final)
	}()
}

func (m *Manager) pull(ctx context.Context, name string) error {
	if err := m.Ensure(ctx); err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"model": name, "stream": true})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url("/api/pull"), strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	for k, v := range m.headers() {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req) // no overall timeout: downloads can take a while
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return llm.HTTPError("ollama", resp, data)
	}
	sc := bufio.NewScanner(resp.Body)
	var last time.Time
	var lastStatus string
	for sc.Scan() {
		var line struct {
			Status    string `json:"status"`
			Completed int64  `json:"completed"`
			Total     int64  `json:"total"`
			Error     string `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil {
			continue
		}
		if line.Error != "" {
			return errors.New(line.Error)
		}
		// Throttle byte updates to ~10/s (Ollama reports far more often), but
		// never drop a phase change or a finished layer.
		changed := line.Status != lastStatus || (line.Total > 0 && line.Completed == line.Total)
		if changed || time.Since(last) > 100*time.Millisecond {
			m.onProgress(Progress{Model: name, Status: line.Status, Completed: line.Completed, Total: line.Total})
			last, lastStatus = time.Now(), line.Status
		}
	}
	return sc.Err()
}

func (m *Manager) CancelPull(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cancel, ok := m.pulls[name]; ok {
		cancel()
	}
}

// PreloadTimeout bounds loading a model into memory. The first load after
// installing a model or updating the GPU driver can take about a minute
// while the driver prepares its code, far longer than a normal reply.
const PreloadTimeout = 3 * time.Minute

// Preload loads a model into memory if it isn't already, so that time
// isn't charged to a request's per-call limit. It reports whether it had
// to load. Failures (e.g. model not installed) are for the request itself
// to report, with its usual hint.
//
// numCtx must match the context window the requests use: Ollama reloads a
// model whose window changes, so a mismatch loaded it twice (measured: a
// 6.8 s preload, then 5.5 s more on the first request).
func (m *Manager) Preload(ctx context.Context, model string, numCtx int) (loaded bool, err error) {
	if running, err := m.Running(ctx); err == nil {
		for _, r := range running {
			if sameModel(r.Name, model) {
				return false, nil
			}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, PreloadTimeout)
	defer cancel()
	// An empty prompt loads the model and returns; the chat call that
	// follows sets the keep-alive.
	body := map[string]any{"model": model}
	if numCtx > 0 {
		body["options"] = map[string]any{"num_ctx": numCtx}
	}
	return true, llm.PostJSON(ctx, "ollama", m.url("/api/generate"), m.headers(), body, nil)
}

// KeepLoaded renews the keep-alive of each of these models that is loaded
// right now (one not loaded stays unloaded: the user may have freed it).
// numCtx must match the chat requests', or Ollama reloads the model.
func (m *Manager) KeepLoaded(ctx context.Context, models []string, lease string, numCtx int) {
	running, err := m.Running(ctx)
	if err != nil {
		return
	}
	for _, r := range running {
		for _, name := range models {
			if !sameModel(r.Name, name) {
				continue
			}
			body := map[string]any{"model": r.Name, "keep_alive": lease}
			if numCtx > 0 {
				body["options"] = map[string]any{"num_ctx": numCtx}
			}
			llm.PostJSON(ctx, "ollama", m.url("/api/generate"), m.headers(), body, nil)
		}
	}
}

// Unload frees a model's memory now instead of waiting for keep-alive.
func (m *Manager) Unload(ctx context.Context, name string) error {
	return llm.PostJSON(ctx, "ollama", m.url("/api/generate"), m.headers(), map[string]any{"model": name, "keep_alive": 0}, nil)
}

// Delete removes a model from disk.
func (m *Manager) Delete(ctx context.Context, name string) error {
	return llm.DoJSON(ctx, "ollama", http.MethodDelete, m.url("/api/delete"), m.headers(), map[string]any{"model": name}, nil)
}

// Stop shuts down a server thynote started. It refuses to touch one the
// user runs themselves.
func (m *Manager) Stop(ctx context.Context) error {
	m.mu.Lock()
	cmd, job := m.cmd, m.job
	m.mu.Unlock()
	if cmd == nil {
		return errors.New("Ollama was started outside thynote, so thynote leaves it running")
	}
	m.unloadAll(ctx)
	m.mu.Lock()
	m.cmd, m.job = nil, nil
	m.mu.Unlock()
	if job != nil {
		return job.Close() // closing the job ends the server and any runners
	}
	return cmd.Process.Kill()
}

// Shutdown runs when thynote exits: cancel downloads, free memory, and stop
// the server if thynote started it. ours are the models thynote uses.
func (m *Manager) Shutdown(ctx context.Context, ours []string) {
	m.mu.Lock()
	for _, cancel := range m.pulls {
		cancel()
	}
	startedByUs := m.cmd != nil
	m.mu.Unlock()

	if startedByUs {
		m.Stop(ctx)
		return
	}
	if !m.reachable(ctx) {
		return
	}
	running, _ := m.Running(ctx)
	for _, r := range running {
		for _, name := range ours {
			if sameModel(r.Name, name) {
				m.Unload(ctx, r.Name)
			}
		}
	}
}

func (m *Manager) unloadAll(ctx context.Context) {
	running, _ := m.Running(ctx)
	for _, r := range running {
		m.Unload(ctx, r.Name)
	}
}

func sameModel(a, b string) bool {
	norm := func(s string) string { return strings.TrimSuffix(strings.ToLower(s), ":latest") }
	return norm(a) == norm(b)
}

func findBinary() string {
	if p, err := exec.LookPath("ollama"); err == nil {
		return p
	}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		p := filepath.Join(local, "Programs", "Ollama", "ollama.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
