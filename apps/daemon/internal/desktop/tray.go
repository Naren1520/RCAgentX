//go:build windows || linux

package desktop

import (
	"runtime"
	"sync"

	"fyne.io/systray"

	"rcagentx/apps/daemon/internal/engine"
)

const hasTray = true

// tray is the icon near the clock. It shows whether the laptop is reachable
// at a glance and is the way back to the window after it has been closed.
type tray struct {
	app    *App
	ready  chan struct{}
	once   sync.Once
	status *systray.MenuItem
	toggle *systray.MenuItem

	mu sync.Mutex
	on bool
}

func trayIcon(on bool) []byte {
	if runtime.GOOS == "windows" {
		return ico(markPNG(32, on), 32)
	}
	return markPNG(32, on)
}

func startTray(app *App) *tray {
	t := &tray{app: app, ready: make(chan struct{})}
	go func() {
		// The tray needs a thread of its own with its own message loop.
		runtime.LockOSThread()
		systray.Run(t.build, nil)
	}()
	return t
}

func (t *tray) build() {
	systray.SetIcon(trayIcon(false))
	systray.SetTooltip("RCAgentX")
	systray.SetOnTapped(t.app.show)
	open := systray.AddMenuItem("Open RCAgentX", "")
	t.status = systray.AddMenuItem("Signed out", "")
	t.status.Disable()
	t.toggle = systray.AddMenuItem("Switch on", "")
	t.toggle.Hide()
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit RCAgentX", "This laptop stops being reachable")
	close(t.ready)

	for {
		select {
		case <-open.ClickedCh:
			t.app.show()
		case <-t.toggle.ClickedCh:
			t.mu.Lock()
			on := t.on
			t.mu.Unlock()
			go t.app.opts.Engine.SetEnabled(!on)
		case <-quit.ClickedCh:
			t.app.Quit()
			return
		}
	}
}

func (t *tray) update(v View) {
	if t == nil {
		return
	}
	<-t.ready
	label, on, canToggle := "Signed out", false, false
	switch v.Phase {
	case engine.PhaseSigningIn:
		label = "Waiting for sign-in"
	case engine.PhaseOff:
		label, canToggle = "Off: not reachable", true
	case engine.PhaseConnecting:
		label, on, canToggle = "Connecting…", true, true
	case engine.PhaseOn:
		label, on, canToggle = "On: reachable from your account", true, true
	}
	t.mu.Lock()
	t.on = on
	t.mu.Unlock()

	systray.SetIcon(trayIcon(v.Phase == engine.PhaseOn))
	systray.SetTooltip("RCAgentX: " + label)
	t.status.SetTitle(label)
	if !canToggle {
		t.toggle.Hide()
		return
	}
	if on {
		t.toggle.SetTitle("Switch off")
	} else {
		t.toggle.SetTitle("Switch on")
	}
	t.toggle.Show()
}

func (t *tray) stop() {
	if t == nil {
		return
	}
	t.once.Do(systray.Quit)
}
