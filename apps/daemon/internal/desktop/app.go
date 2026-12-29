// Package desktop is the window and tray icon of the laptop program. It holds
// no logic of its own: every button calls the engine, and every screen is
// drawn from the engine's state.
package desktop

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"os/exec"
	"runtime"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"rcagentx/apps/daemon/internal/applog"
	"rcagentx/apps/daemon/internal/autostart"
	"rcagentx/apps/daemon/internal/engine"
	"rcagentx/apps/daemon/internal/install"
)

//go:embed ui
var uiFiles embed.FS

// Options are fixed for the life of the program.
type Options struct {
	Engine     *engine.Engine
	Version    string
	DataDir    string
	Background bool // started at login: do not open the window
	// NeedsInstall shows the install screen instead of the app.
	NeedsInstall bool
}

// View is everything the interface draws. It never contains credentials.
type View struct {
	engine.State
	NeedsInstall bool   `json:"needs_install"`
	InstallPath  string `json:"install_path"`
	Autostart    bool   `json:"autostart"`
	Version      string `json:"version"`
	Platform     string `json:"platform"`
}

// Result is what every button press returns: the new view, and a problem to
// show if the action did not work.
type Result struct {
	View    View            `json:"view"`
	Problem *engine.Problem `json:"problem,omitempty"`
}

// App is the object the interface calls. Each exported method is one action.
type App struct {
	opts Options
	ctx  context.Context
	exe  string
	tray *tray
}

func (a *App) view() View {
	return View{
		State:        a.opts.Engine.State(),
		NeedsInstall: a.opts.NeedsInstall,
		InstallPath:  install.Location(),
		Autostart:    autostart.Enabled(a.exe),
		Version:      a.opts.Version,
		Platform:     runtime.GOOS,
	}
}

func (a *App) result(err error) Result {
	r := Result{View: a.view()}
	if err == nil {
		return r
	}
	var p *engine.Problem
	if !errors.As(err, &p) {
		slog.Error("action failed", "err", err)
		p = &engine.Problem{Code: "unknown", Title: "That did not work.", Detail: "Technical detail: " + applog.Redact(err.Error())}
	}
	r.Problem = p
	return r
}

// State returns the current view. The interface calls it once when it loads.
func (a *App) State() View { return a.view() }

// SignIn starts signing in and opens the approval page in the browser.
func (a *App) SignIn() Result {
	name, _ := os.Hostname()
	if name == "" {
		name = "My laptop"
	}
	state, err := a.opts.Engine.SignIn(name)
	if err == nil {
		a.openInBrowser(state.VerifyURL)
	}
	return a.result(err)
}

// OpenSignInPage opens the approval page again.
func (a *App) OpenSignInPage() { a.openInBrowser(a.opts.Engine.State().VerifyURL) }

// openInBrowser only ever opens a web page, and only an encrypted one unless
// it is on this machine. The address comes from the server, so it is checked.
func (a *App) openInBrowser(raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		slog.Warn("refusing to open an address that is not a secure web page")
		return
	}
	wruntime.BrowserOpenURL(a.ctx, u.String())
}

// CopyCode puts the sign-in code on the clipboard.
func (a *App) CopyCode() bool {
	code := a.opts.Engine.State().Code
	return code != "" && wruntime.ClipboardSetText(a.ctx, code) == nil
}

// CancelSignIn stops waiting for approval.
func (a *App) CancelSignIn() Result {
	a.opts.Engine.CancelSignIn()
	return a.result(nil)
}

// SignOut ends this laptop's access and forgets the account.
func (a *App) SignOut() Result {
	a.opts.Engine.SignOut()
	return a.result(nil)
}

// SetEnabled is the on/off switch.
func (a *App) SetEnabled(on bool) Result {
	_, err := a.opts.Engine.SetEnabled(on)
	return a.result(err)
}

// ChooseFolder asks for the project folder with the system's folder picker.
func (a *App) ChooseFolder() Result {
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{
		Title:            "Choose the project folder agents may work in",
		DefaultDirectory: a.opts.Engine.State().Folder,
	})
	if err != nil {
		// A default folder that no longer exists makes some systems refuse; ask again without it.
		dir, err = wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: "Choose the project folder agents may work in"})
	}
	if err != nil {
		return a.result(err)
	}
	if dir == "" { // cancelled
		return a.result(nil)
	}
	_, err = a.opts.Engine.SetFolder(dir)
	return a.result(err)
}

// SetPermission chooses what agents may do: "read-only", "ask" or "accept-edits".
func (a *App) SetPermission(mode string) Result {
	_, err := a.opts.Engine.SetPermission(mode)
	return a.result(err)
}

// SetAutostart chooses whether the app starts when the laptop starts.
func (a *App) SetAutostart(on bool) Result {
	return a.result(autostart.Set(a.exe, on))
}

// RefreshAgents looks again for installed coding agents.
func (a *App) RefreshAgents() Result {
	a.opts.Engine.RefreshAgents()
	return a.result(nil)
}

// Install copies the app to its permanent place and restarts it from there.
func (a *App) Install(startAtLogin bool) Result {
	target, err := install.Install(a.opts.Version)
	if err != nil {
		slog.Error("install failed", "err", err)
		return a.result(&engine.Problem{Code: "install", Title: "RCAgentX could not be installed.", Detail: "Close any other copy of RCAgentX and try again. Technical detail: " + applog.Redact(err.Error())})
	}
	if err := autostart.Set(target, startAtLogin); err != nil {
		slog.Warn("could not set start at login", "err", err)
	}
	if err := install.Relaunch(target); err != nil {
		slog.Error("could not start the installed app", "err", err)
		return a.result(&engine.Problem{Code: "install", Title: "Installed, but it could not be started.", Detail: "Open RCAgentX from the Start menu."})
	}
	slog.Info("installed", "path", target)
	wruntime.Quit(a.ctx)
	return a.result(nil)
}

// OpenLogs shows the folder with the log file, for sending to support.
func (a *App) OpenLogs() {
	dir := applog.Dir(a.opts.DataDir)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		slog.Warn("could not open the log folder", "err", err)
	}
}

// Quit closes the app completely. The laptop stops being reachable.
func (a *App) Quit() { wruntime.Quit(a.ctx) }

func (a *App) show() {
	if a.ctx == nil {
		return
	}
	wruntime.WindowShow(a.ctx)
	wruntime.WindowUnminimise(a.ctx)
}

// Run opens the window and blocks until the app quits.
func Run(opts Options) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	app := &App{opts: opts, exe: exe}
	ui, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return err
	}

	// Closing the window keeps the app running where there is a tray icon to
	// bring it back; the laptop stays reachable until the switch is off.
	hideOnClose := hasTray && !opts.NeedsInstall

	return wails.Run(&options.App{
		Title:     install.AppName,
		Width:     420,
		Height:    700,
		MinWidth:  380,
		MinHeight: 560,
		MaxWidth:  560,
		// Stone, the page colour, so there is no white flash while loading.
		BackgroundColour:  &options.RGBA{R: 0xee, G: 0xf0, B: 0xeb, A: 0xff},
		AssetServer:       &assetserver.Options{Assets: ui},
		StartHidden:       opts.Background && hideOnClose,
		HideWindowOnClose: hideOnClose,
		SingleInstanceLock: &options.SingleInstanceLock{
			// The installer copy and the installed copy must not block each other.
			UniqueId:               map[bool]string{true: "rcagentx-setup-6f1c", false: "rcagentx-desktop-6f1c"}[opts.NeedsInstall],
			OnSecondInstanceLaunch: func(options.SecondInstanceData) { app.show() },
		},
		Windows: &windows.Options{
			WebviewUserDataPath: opts.DataDir + string(os.PathSeparator) + "webview",
			Theme:               windows.Light,
		},
		OnStartup: func(ctx context.Context) {
			app.ctx = ctx
			opts.Engine.Watch(func(engine.State) {
				v := app.view()
				wruntime.EventsEmit(ctx, "view", v)
				app.tray.update(v)
			})
			if hideOnClose {
				app.tray = startTray(app)
				app.tray.update(app.view())
			}
		},
		OnShutdown: func(context.Context) {
			app.tray.stop()
			opts.Engine.Close()
		},
		Bind: []interface{}{app},
	})
}
