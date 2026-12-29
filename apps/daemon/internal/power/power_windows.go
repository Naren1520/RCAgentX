//go:build windows

// Package power stops the laptop from going to sleep while the daemon runs.
package power

import (
	"context"
	"runtime"
	"syscall"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

// KeepAwake blocks idle sleep until ctx is cancelled. Closing the lid can
// still sleep the laptop; that is a Windows power setting the user controls.
func KeepAwake(ctx context.Context) {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	go func() {
		// The setting belongs to the calling thread, so stay on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		_, _, _ = proc.Call(uintptr(esContinuous | esSystemRequired))
		<-ctx.Done()
		_, _, _ = proc.Call(uintptr(esContinuous))
	}()
}

// Note describes what KeepAwake does on this platform.
const Note = "Idle sleep is blocked while this runs. Keep the lid open, or set the lid action to \"Do nothing\"."
