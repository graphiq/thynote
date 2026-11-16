//go:build darwin

package localai

import (
	"strings"

	"golang.org/x/sys/unix"
)

// On a Mac there's no /proc: memory and the CPU's name come from sysctl.
// Apple Silicon has no separate graphics memory (the GPU shares RAM), so no
// VRAM is reported and estimates go by RAM.
func osGPU() (string, int64) { return "", 0 }

func osMemory() int64 {
	n, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return int64(n)
}

func osCPU() string {
	name, err := unix.Sysctl("machdep.cpu.brand_string") // "Apple M2 Pro", "Intel(R) Core(TM) i7…"
	if err != nil {
		return ""
	}
	return strings.TrimSpace(name)
}
