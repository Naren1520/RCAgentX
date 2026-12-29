//go:build !windows

package agents

import (
	"os/exec"
	"syscall"
)

// killTree puts the agent in its own process group and signals the whole
// group on cancellation, so anything the agent spawned stops with it.
func killTree(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}

// noWindow is only needed on Windows.
func noWindow(*exec.Cmd) {}
