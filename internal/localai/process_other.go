//go:build !windows

package localai

import (
	"io"
	"os"
	"os/exec"
	"syscall"
)

// configure gives the server its own process group so it can be stopped
// together with the runners it spawns.
func configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

type group int

// Close ends the whole process group.
func (g group) Close() error { return syscall.Kill(-int(g), syscall.SIGTERM) }

func bindToProcess(p *os.Process) (io.Closer, error) { return group(p.Pid), nil }
