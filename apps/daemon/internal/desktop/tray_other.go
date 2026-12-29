//go:build !windows && !linux

package desktop

// On macOS the app stays in the Dock, which does the tray icon's job.
const hasTray = false

type tray struct{}

func startTray(*App) *tray { return nil }
func (*tray) update(View)  {}
func (*tray) stop()        {}
