package localai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// fakeOllama emulates the endpoints the manager uses.
type fakeOllama struct {
	mu       sync.Mutex
	loaded   []string
	unloaded []string
}

func (f *fakeOllama) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/version", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"version":"0.9.0"}`)
	})
	mux.HandleFunc("/api/ps", func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var models []map[string]any
		for _, m := range f.loaded {
			models = append(models, map[string]any{"name": m, "size": 2 << 30, "size_vram": 1 << 30, "expires_at": time.Now().Add(time.Minute)})
		}
		json.NewEncoder(w).Encode(map[string]any{"models": models})
	})
	mux.HandleFunc("/api/generate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model     string `json:"model"`
			KeepAlive int    `json:"keep_alive"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		if body.KeepAlive == 0 {
			f.unloaded = append(f.unloaded, body.Model)
		}
		fmt.Fprint(w, `{}`)
	})
	mux.HandleFunc("/api/pull", func(w http.ResponseWriter, _ *http.Request) {
		for _, line := range []string{
			`{"status":"pulling manifest"}`,
			`{"status":"downloading","completed":50,"total":100}`,
			`{"status":"success"}`,
		} {
			fmt.Fprintln(w, line)
			w.(http.Flusher).Flush()
		}
	})
	return mux
}

func TestRunningReportsMemoryAndGPUShare(t *testing.T) {
	f := &fakeOllama{loaded: []string{"llama3.2:latest"}}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	m := New(func() string { return srv.URL }, func(Progress) {})

	got, err := m.Running(context.Background())
	if err != nil || len(got) != 1 {
		t.Fatalf("running: %v %+v", err, got)
	}
	if got[0].Name != "llama3.2" || got[0].SizeVRAM*2 != got[0].Size {
		t.Fatalf("unexpected %+v", got[0])
	}
}

// Ollama started outside thynote: only thynote's own models are unloaded.
func TestShutdownUnloadsOnlyOurModels(t *testing.T) {
	f := &fakeOllama{loaded: []string{"llama3.2:latest", "someone-elses-model"}}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	m := New(func() string { return srv.URL }, func(Progress) {})

	m.Shutdown(context.Background(), []string{"llama3.2", "nomic-embed-text"})
	if len(f.unloaded) != 1 || !sameModel(f.unloaded[0], "llama3.2") {
		t.Fatalf("unloaded %v", f.unloaded)
	}
	if err := m.Stop(context.Background()); err == nil {
		t.Fatal("must refuse to stop an Ollama it didn't start")
	}
}

func TestPullStreamsProgressThenDone(t *testing.T) {
	f := &fakeOllama{}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	var mu sync.Mutex
	var events []Progress
	done := make(chan struct{})
	m := New(func() string { return srv.URL }, func(p Progress) {
		mu.Lock()
		events = append(events, p)
		mu.Unlock()
		if p.Done {
			close(done)
		}
	})
	m.Pull("llama3.2")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("pull never finished")
	}
	mu.Lock()
	defer mu.Unlock()
	last := events[len(events)-1]
	if last.Status != "done" || last.Error != "" {
		t.Fatalf("final %+v", last)
	}
	sawProgress := false
	for _, e := range events {
		sawProgress = sawProgress || (e.Total == 100 && e.Completed == 50)
	}
	if !sawProgress {
		t.Fatalf("no byte progress in %+v", events)
	}
}

func TestPreloadSkipsModelsAlreadyInMemory(t *testing.T) {
	f := &fakeOllama{loaded: []string{"llama3.2:latest"}}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	m := New(func() string { return srv.URL }, func(Progress) {})

	if loaded, err := m.Preload(context.Background(), "llama3.2", 8192); err != nil || loaded {
		t.Fatalf("already loaded: loaded=%v err=%v", loaded, err)
	}
	if loaded, err := m.Preload(context.Background(), "qwen2.5:7b", 8192); err != nil || !loaded {
		t.Fatalf("cold model: loaded=%v err=%v", loaded, err)
	}
}
