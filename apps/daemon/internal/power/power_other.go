//go:build !windows

// Package power stops the laptop from going to sleep while the daemon runs.
package power

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
)

// KeepAwake blocks idle sleep until ctx is cancelled. On macOS it runs
// `caffeinate` tied to this process; on Linux it is left to the user.
func KeepAwake(ctx context.Context) {
	if runtime.GOOS != "darwin" {
		return
	}
	cmd := exec.CommandContext(ctx, "caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	_ = cmd.Start()
}

// Note describes what KeepAwake does on this platform.
const Note = "On macOS idle sleep is blocked while this runs. On Linux, disable suspend yourself (for example with systemd-inhibit)."
