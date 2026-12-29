//go:build windows

package agents

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// noWindow stops a console window flashing up when the desktop app, which
// has no console of its own, starts a command-line program.
func noWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// killTree makes cancellation end the whole process tree. Agent CLIs on
// Windows are often a launcher that starts node, so killing only the launcher
// would leave the real agent running.
func killTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		noWindow(kill)
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
