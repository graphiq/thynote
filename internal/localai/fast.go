package localai

import "strings"

// FastSettings are Ollama server settings that make local models faster on
// small GPUs. Flash attention plus an 8-bit context cache roughly halve the
// memory the context takes, so more of the model fits on the GPU. Measured
// on an RTX 3060 Laptop (6 GB) with qwen3:8b at 8K: 15 → 21.6 tokens/s,
// 63% → 70% on the GPU, load 10.9 s → 4.7 s, assistant requests 7.1 s →
// 4.2 s, with eval scores unchanged.
var FastSettings = map[string]string{
	"OLLAMA_FLASH_ATTENTION": "1",
	"OLLAMA_KV_CACHE_TYPE":   "q8_0",
}

// FastEnv adds FastSettings to an environment, leaving any the user has set
// themselves alone.
func FastEnv(env []string) []string {
	out := append([]string{}, env...)
	for k, v := range FastSettings {
		set := false
		for _, e := range env {
			if strings.HasPrefix(strings.ToUpper(e), k+"=") {
				set = true
				break
			}
		}
		if !set {
			out = append(out, k+"="+v)
		}
	}
	return out
}
