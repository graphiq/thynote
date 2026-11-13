package localai

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Hardware is what decides how a local model will run: mostly whether it
// fits in the GPU's memory.
type Hardware struct {
	GPU   string `json:"gpu"`  // "" when none was found
	VRAM  int64  `json:"vram"` // bytes of dedicated GPU memory
	RAM   int64  `json:"ram"`  // bytes of system memory
	CPU   string `json:"cpu"`
	Cores int    `json:"cores"` // logical processors
}

// DetectHardware reads the GPU (NVIDIA's own tool first, which is exact,
// then what the OS reports), memory and CPU. It takes well under a second.
func DetectHardware(ctx context.Context) Hardware {
	hw := Hardware{Cores: runtime.NumCPU()}
	hw.GPU, hw.VRAM = nvidiaGPU(ctx)
	if hw.GPU == "" {
		hw.GPU, hw.VRAM = osGPU()
	}
	hw.RAM, hw.CPU = osMemory(), osCPU()
	return hw
}

// nvidiaGPU asks nvidia-smi, which reports VRAM exactly. (Windows' own
// figure tops out at 4 GB in the commonly used field.)
func nvidiaGPU(ctx context.Context) (string, int64) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits")
	configure(cmd) // no console window flashing up
	out, err := cmd.Output()
	if err != nil {
		return "", 0
	}
	var best string
	var bestMB int64
	sc := bufio.NewScanner(bytes.NewReader(out))
	for sc.Scan() { // one line per GPU; keep the biggest
		name, mem, ok := strings.Cut(sc.Text(), ",")
		if !ok {
			continue
		}
		mb, _ := strconv.ParseInt(strings.TrimSpace(mem), 10, 64)
		if mb > bestMB {
			best, bestMB = strings.TrimSpace(name), mb
		}
	}
	return best, bestMB << 20
}

// Fit is how a model is expected to run on this hardware.
type Fit struct {
	Level    string  `json:"level"`    // gpu | split | cpu | too_big
	Need     int64   `json:"need"`     // bytes of memory it needs at this context size
	GPUShare float64 `json:"gpuShare"` // share of it on the GPU, 0–1
	Label    string  `json:"label"`    // "Runs on your GPU", ...
	Detail   string  `json:"detail"`   // one sentence for the tooltip
}

// gb is a decimal gigabyte, as Ollama reports sizes ("5.2 GB" = 5.2e9 bytes).
const gb = 1_000_000_000

// Estimate predicts how a model of fileSize bytes runs with a context of
// ctxTokens. Calibrated on an RTX 3060 Laptop (6 GiB): qwen3:8b (5.2 GB)
// needed 6.0 GB at 4K and 6.6 GB at 8K, and Ollama put 70% / 63% of it on
// the GPU, i.e. it used about 4.2 GB of the card's 6.4 GB.
func Estimate(hw Hardware, fileSize int64, ctxTokens int) Fit {
	// Memory needed: the weights, a little working space, and the context
	// cache, which grows with the window and with the model's size.
	kvPer1K := 0.15 * gb * float64(fileSize) / (5.2 * gb)
	need := fileSize + 0.2*gb + int64(kvPer1K*float64(ctxTokens)/1024)

	// Ollama keeps part of the GPU's memory back (the screen, other apps,
	// its own buffers): measured at about 2.2 GB, or a fifth on big cards.
	usable := hw.VRAM - max(int64(2.2*gb), hw.VRAM/5)
	freeRAM := hw.RAM / 2 // leave the rest for Windows and your apps

	f := Fit{Need: need}
	switch {
	case hw.VRAM > 0 && need <= usable:
		f.Level, f.GPUShare = "gpu", 1
		f.Label = "Runs on your GPU"
		f.Detail = "Fits in your graphics card's memory, so replies come quickly."
	case hw.VRAM > 0 && usable > 0 && need <= usable+freeRAM:
		f.Level, f.GPUShare = "split", float64(usable)/float64(need)
		if f.GPUShare >= 0.6 {
			f.Label = "Mostly on your GPU"
			f.Detail = "A little doesn't fit in your graphics card's memory and runs on the processor, so it's somewhat slower."
		} else {
			f.Label = "Partly on your GPU · slow"
			f.Detail = "Much of it doesn't fit in your graphics card's memory and runs on the processor, so replies are slow."
		}
	case need <= freeRAM:
		f.Level = "cpu"
		f.Label = "Runs on the processor · slow"
		f.Detail = "No usable graphics card memory for it, so it runs on the processor. Fine for short answers, slow for long ones."
	default:
		f.Level = "too_big"
		f.Label = "Too big for this computer"
		f.Detail = "It needs more memory than this computer has free. It may not load, or slow everything down."
	}
	return f
}

// ParseSize reads a catalog size like "5.2 GB" or "274 MB".
func ParseSize(s string) int64 {
	num, unit, _ := strings.Cut(strings.TrimSpace(s), " ")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil {
		return 0
	}
	switch strings.ToUpper(unit) {
	case "GB":
		return int64(n * gb)
	case "MB":
		return int64(n * 1e6)
	}
	return 0
}
