package localai

import (
	"slices"
	"testing"
)

func TestFastEnvKeepsUserChoices(t *testing.T) {
	env := FastEnv([]string{"PATH=x", "OLLAMA_KV_CACHE_TYPE=f16"})
	if !slices.Contains(env, "OLLAMA_FLASH_ATTENTION=1") {
		t.Fatalf("flash attention not added: %v", env)
	}
	if slices.Contains(env, "OLLAMA_KV_CACHE_TYPE=q8_0") {
		t.Fatalf("overrode the user's cache type: %v", env)
	}
}
