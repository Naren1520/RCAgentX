//go:build windows

package agents

import (
	"os/exec"
	"strconv"
)

// killTree makes cancellation end the whole process tree. Agent CLIs on
// Windows are often a launcher that starts node, so killing only the launcher
// would leave the real agent running.
func killTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
