//go:build !windows

package pdf

import "os/exec"

// Supported: only Windows' engine can write a PDF without its print window.
func Supported() bool { return false }

// Worker is never started here (Render refuses first).
func Worker(string) int { return 2 }

func hideWindow(*exec.Cmd) {}
