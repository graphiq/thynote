package localai

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// "Until I quit" renews a lease on the models that are loaded, with the
// chat requests' context size (or Ollama would reload them), and leaves
// alone a model the user unloaded.
func TestKeepLoadedRenewsOnlyLoadedModels(t *testing.T) {
	var mu sync.Mutex
	var renewed []map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ps", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"models":[{"name":"qwen3:8b","size":5,"size_vram":5}]}`)
	})
	mux.HandleFunc("/api/generate", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		renewed = append(renewed, body)
		mu.Unlock()
		fmt.Fprint(w, `{}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	m := New(func() string { return srv.URL }, func(Progress) {})

	m.KeepLoaded(context.Background(), []string{"qwen3:8b", "llama3.2"}, "30m", 8192)

	if len(renewed) != 1 {
		t.Fatalf("renewed %d models, want 1 (llama3.2 isn't loaded): %v", len(renewed), renewed)
	}
	r := renewed[0]
	opts, _ := r["options"].(map[string]any)
	if r["model"] != "qwen3:8b" || r["keep_alive"] != "30m" || opts["num_ctx"] != float64(8192) {
		t.Fatalf("%v", r)
	}
}
