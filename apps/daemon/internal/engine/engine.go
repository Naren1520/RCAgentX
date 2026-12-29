// Package engine is the part of the laptop program that has no user
// interface: it signs the laptop in, keeps it connected while switched on,
// and reports what is happening. The desktop window and the command line are
// both thin layers over it.
package engine

import (
	"context"
	"crypto/x509"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/applog"
	"rcagentx/apps/daemon/internal/creds"
	"rcagentx/apps/daemon/internal/link"
	"rcagentx/apps/daemon/internal/pairing"
	"rcagentx/apps/daemon/internal/power"
	"rcagentx/apps/daemon/internal/sessions"
	"rcagentx/apps/daemon/internal/settings"
	"rcagentx/packages/common/protocol"
)

// Phase is the one thing the laptop is doing right now.
type Phase string

const (
	PhaseSignedOut  Phase = "signed_out" // not connected to any account
	PhaseSigningIn  Phase = "signing_in" // waiting for approval in the browser
	PhaseOff        Phase = "off"        // signed in, switched off: unreachable
	PhaseConnecting Phase = "connecting" // switched on, not connected yet
	PhaseOn         Phase = "on"         // connected: reachable from the account
)

// Problem is something the person should know about, in words they can act on.
type Problem struct {
	Code   string `json:"code"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

func (p *Problem) Error() string { return p.Title + " " + p.Detail }

// State is a snapshot for the user interface. It never contains credentials.
type State struct {
	Phase         Phase            `json:"phase"`
	DeviceName    string           `json:"device_name"`
	Code          string           `json:"code,omitempty"`
	VerifyURL     string           `json:"verify_url,omitempty"`
	CodeExpiresAt *time.Time       `json:"code_expires_at,omitempty"`
	Folder        string           `json:"folder"`
	Permission    string           `json:"permission"` // "read-only", "ask" or "accept-edits"
	Agents        []protocol.Agent `json:"agents"`
	Working       int              `json:"working"`
	Problem       *Problem         `json:"problem,omitempty"`
}

// Pairing is the part of the API the engine uses.
type Pairing interface {
	Begin(ctx context.Context, deviceName, platform string) (pairing.Start, error)
	Wait(ctx context.Context, s pairing.Start) (pairing.Approved, error)
	RevokeSelf(ctx context.Context, deviceToken string) error
}

// Dial stays connected to the relay until ctx ends, or returns
// link.ErrUnpaired when the laptop has been removed from the account.
type Dial func(ctx context.Context, relayURL, token string, registry *agents.Registry, mgr *sessions.Manager, onStatus func(bool, error)) error

// Config says where everything lives. Pairing, Dial and Registry have
// working defaults; tests replace them.
type Config struct {
	APIURL   string
	RelayURL string
	DataDir  string
	Creds    *creds.Store
	Pairing  Pairing
	Dial     Dial
	Registry *agents.Registry
}

type Engine struct {
	cfg  Config
	root context.Context

	ctl sync.Mutex // one command (sign in, switch, change folder) at a time

	mu       sync.Mutex
	state    State
	creds    *creds.Credentials
	settings settings.Settings
	watchers []func(State)
	gen      int // bumped whenever the connection is replaced
	stopRun  context.CancelFunc
	runDone  chan struct{}
	mgr      *sessions.Manager
	stopSign context.CancelFunc
}

// New loads saved state. Call Start to act on it.
func New(cfg Config) (*Engine, error) {
	if err := creds.CheckURL(cfg.APIURL, "https", "http"); err != nil {
		return nil, err
	}
	if err := creds.CheckURL(cfg.RelayURL, "wss", "ws"); err != nil {
		return nil, err
	}
	if cfg.Pairing == nil {
		cfg.Pairing = pairing.NewClient(cfg.APIURL)
	}
	if cfg.Registry == nil {
		cfg.Registry = agents.NewRegistry()
	}
	if cfg.Dial == nil {
		cfg.Dial = func(ctx context.Context, relayURL, token string, registry *agents.Registry, mgr *sessions.Manager, onStatus func(bool, error)) error {
			l := link.New(relayURL, token, registry, mgr)
			l.OnStatus = onStatus
			return l.Run(ctx)
		}
	}
	e := &Engine{cfg: cfg, settings: settings.Load(cfg.DataDir)}
	e.state = State{Phase: PhaseSignedOut, Folder: e.settings.WorkDir, Permission: e.settings.Mode(), Agents: []protocol.Agent{}}

	c, err := cfg.Creds.Load()
	switch {
	case err == nil:
		e.creds = &c
		e.state.Phase = PhaseOff
		e.state.DeviceName = c.DeviceName
	case !errors.Is(err, creds.ErrNotPaired):
		slog.Error("could not read the saved sign-in", "err", err)
		e.state.Problem = &Problem{Code: "creds_unreadable", Title: "Your sign-in could not be read.", Detail: "Sign in again to reconnect this laptop."}
	}
	return e, nil
}

// Start connects if the laptop was left switched on. Everything the engine
// starts ends when ctx does.
func (e *Engine) Start(ctx context.Context) {
	e.root = ctx
	go e.RefreshAgents()
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	on := e.creds != nil && e.settings.Enabled
	e.mu.Unlock()
	if on {
		e.connect()
	}
}

// Watch calls fn with every new state. fn must not call back into the engine.
func (e *Engine) Watch(fn func(State)) {
	e.mu.Lock()
	e.watchers = append(e.watchers, fn)
	e.mu.Unlock()
}

// State returns the current snapshot.
func (e *Engine) State() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshot()
}

func (e *Engine) snapshot() State {
	s := e.state
	if e.mgr != nil {
		s.Working = e.mgr.Running()
	}
	return s
}

// update changes the state under the lock and tells the watchers.
func (e *Engine) update(change func(s *State)) {
	e.mu.Lock()
	change(&e.state)
	s := e.snapshot()
	watchers := append([]func(State){}, e.watchers...)
	e.mu.Unlock()
	for _, fn := range watchers {
		fn(s)
	}
}

// RefreshAgents looks again for coding agents installed on this laptop.
func (e *Engine) RefreshAgents() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	list := e.cfg.Registry.List(ctx)
	e.update(func(s *State) { s.Agents = list })
}

// ---- Signing in and out -----------------------------------------------------

// SignIn asks the server for a code and waits, in the background, for the
// person to approve it in their browser. The returned state has the code and
// the page to open.
func (e *Engine) SignIn(deviceName string) (State, error) {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	paired, signing := e.creds != nil, e.stopSign != nil
	e.mu.Unlock()
	if paired || signing {
		return e.State(), nil
	}

	ctx, cancel := context.WithTimeout(e.root, 20*time.Second)
	start, err := e.cfg.Pairing.Begin(ctx, deviceName, runtime.GOOS)
	cancel()
	if err != nil {
		p := explain(err, "Sign-in could not start.")
		e.update(func(s *State) { s.Problem = p })
		return e.State(), p
	}

	signCtx, stop := context.WithCancel(e.root)
	expires := time.Now().Add(time.Duration(start.ExpiresIn) * time.Second)
	e.mu.Lock()
	e.stopSign = stop
	e.mu.Unlock()
	e.update(func(s *State) {
		s.Phase, s.Problem = PhaseSigningIn, nil
		s.Code, s.VerifyURL, s.CodeExpiresAt = start.Code, start.VerifyURLComplete, &expires
		s.DeviceName = deviceName
	})

	go e.finishSignIn(signCtx, stop, start, deviceName)
	return e.State(), nil
}

func (e *Engine) finishSignIn(ctx context.Context, stop context.CancelFunc, start pairing.Start, deviceName string) {
	approved, err := e.cfg.Pairing.Wait(ctx, start)
	cancelled := ctx.Err() != nil
	stop()

	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	e.stopSign = nil
	e.mu.Unlock()
	clear := func(s *State) { s.Code, s.VerifyURL, s.CodeExpiresAt = "", "", nil }

	if err != nil {
		e.update(func(s *State) {
			clear(s)
			s.Phase = PhaseSignedOut
			switch {
			case cancelled:
				s.Problem = nil
			case errors.Is(err, pairing.ErrExpired):
				s.Problem = &Problem{Code: "code_expired", Title: "The code ran out before it was approved.", Detail: "Choose Sign in to get a new one. Codes last 10 minutes."}
			default:
				s.Problem = explain(err, "Sign-in did not finish.")
			}
		})
		return
	}

	c := creds.Credentials{
		APIURL: e.cfg.APIURL, RelayURL: e.cfg.RelayURL,
		DeviceID: approved.DeviceID, DeviceName: deviceName, DeviceToken: approved.DeviceToken,
	}
	if err := e.cfg.Creds.Save(c); err != nil {
		slog.Error("could not save the sign-in", "err", err)
		// The server has created the device; give it back rather than leave
		// an entry on the account that nothing can use.
		rctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = e.cfg.Pairing.RevokeSelf(rctx, c.DeviceToken)
		cancel()
		e.update(func(s *State) {
			clear(s)
			s.Phase = PhaseSignedOut
			s.Problem = &Problem{Code: "creds_unsaved", Title: "The sign-in could not be saved on this laptop.", Detail: "Check that your user folder is writable, then sign in again. Technical detail: " + applog.Redact(err.Error())}
		})
		return
	}

	e.mu.Lock()
	e.creds = &c
	e.settings.Enabled = true // signing in is a clear wish to be reachable
	e.saveSettingsLocked()
	e.mu.Unlock()
	slog.Info("signed in", "device", c.DeviceID)
	e.update(func(s *State) {
		clear(s)
		s.Phase, s.Problem = PhaseOff, nil
	})
	e.connect()
}

// CancelSignIn gives up waiting for approval.
func (e *Engine) CancelSignIn() {
	e.mu.Lock()
	stop := e.stopSign
	e.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// SignOut disconnects, ends this laptop's access on the server, and deletes
// everything that tied it to the account, including saved transcripts.
func (e *Engine) SignOut() State {
	e.CancelSignIn()
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.disconnect()

	e.mu.Lock()
	c := e.creds
	e.creds = nil
	e.settings.Enabled = false
	e.saveSettingsLocked()
	e.mu.Unlock()

	var problem *Problem
	if c != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := e.cfg.Pairing.RevokeSelf(ctx, c.DeviceToken)
		cancel()
		if err != nil {
			slog.Warn("could not end this laptop's access on the server", "err", err)
			problem = &Problem{Code: "revoke_failed", Title: "Signed out on this laptop only.", Detail: "RCAgentX could not be reached to end this laptop's access. Remove it from your laptops on the website to finish."}
		}
		// Everything under sessions belongs to the sign-in that is ending,
		// including transcripts saved by versions that kept them in one folder.
		if err := os.RemoveAll(filepath.Join(e.cfg.DataDir, "sessions")); err != nil {
			slog.Warn("could not delete saved transcripts", "err", err)
		}
	}
	if err := e.cfg.Creds.Delete(); err != nil {
		slog.Error("could not delete the saved sign-in", "err", err)
	}
	slog.Info("signed out")
	e.update(func(s *State) {
		s.Phase, s.DeviceName, s.Problem, s.Working = PhaseSignedOut, "", problem, 0
	})
	return e.State()
}

// ---- The switch and its settings ----------------------------------------------

// SetEnabled is the on/off switch.
func (e *Engine) SetEnabled(on bool) (State, error) {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	if e.creds == nil {
		e.mu.Unlock()
		return e.State(), &Problem{Code: "signed_out", Title: "Sign in first.", Detail: "This laptop is not connected to an account."}
	}
	e.settings.Enabled = on
	e.saveSettingsLocked()
	e.mu.Unlock()

	e.disconnect()
	if !on {
		e.update(func(s *State) { s.Phase, s.Problem = PhaseOff, nil })
		return e.State(), nil
	}
	if p := e.connect(); p != nil {
		return e.State(), p
	}
	return e.State(), nil
}

// SetFolder changes the project folder agents work in.
func (e *Engine) SetFolder(dir string) (State, error) {
	if err := settings.CheckFolder(dir); err != nil {
		return e.State(), &Problem{Code: "folder", Title: "That folder cannot be used.", Detail: capitalise(err.Error()) + "."}
	}
	return e.reconfigure(func(s *settings.Settings) { s.WorkDir = filepath.Clean(dir) })
}

// SetPermission chooses what agents may do: only read, ask on the phone
// before each change, or change files freely. It can only be called from this
// laptop; nothing that arrives over the network reaches it.
func (e *Engine) SetPermission(mode string) (State, error) {
	if !agents.ValidMode(mode) {
		return e.State(), &Problem{Code: "invalid", Title: "That is not one of the choices.", Detail: "Choose read only, ask me first, or allow changes."}
	}
	return e.reconfigure(func(s *settings.Settings) { s.Permission, s.AllowEdits = mode, false })
}

// reconfigure applies a settings change, reconnecting if switched on. It
// refuses while an agent is working, because reconnecting would stop it.
func (e *Engine) reconfigure(change func(*settings.Settings)) (State, error) {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.mu.Lock()
	if e.mgr != nil && e.mgr.Running() > 0 {
		e.mu.Unlock()
		return e.State(), &Problem{Code: "busy", Title: "An agent is working right now.", Detail: "Wait for it to finish, or stop it from the website, then change this."}
	}
	change(&e.settings)
	e.saveSettingsLocked()
	on := e.creds != nil && e.settings.Enabled
	st := e.settings
	e.mu.Unlock()

	e.disconnect()
	e.update(func(s *State) {
		s.Folder, s.Permission = st.WorkDir, st.Mode()
		if s.Phase == PhaseOn || s.Phase == PhaseConnecting {
			s.Phase = PhaseOff
		}
		if s.Problem != nil && s.Problem.Code == "folder" {
			s.Problem = nil
		}
	})
	if on {
		if p := e.connect(); p != nil {
			return e.State(), p
		}
	}
	return e.State(), nil
}

func (e *Engine) saveSettingsLocked() {
	if err := settings.Save(e.cfg.DataDir, e.settings); err != nil {
		slog.Error("could not save settings", "err", err)
	}
}

func (e *Engine) sessionsDir(deviceID string) string {
	// One folder per sign-in, so transcripts from one account can never be
	// shown to another account that later signs in on the same laptop.
	return filepath.Join(e.cfg.DataDir, "sessions", deviceID)
}

// ---- The connection -------------------------------------------------------------

// connect starts the relay connection. The caller holds ctl.
func (e *Engine) connect() *Problem {
	e.mu.Lock()
	c, st := e.creds, e.settings
	e.mu.Unlock()
	if c == nil {
		return nil
	}
	fail := func(p *Problem) *Problem {
		e.update(func(s *State) { s.Phase, s.Problem = PhaseOff, p })
		return p
	}
	if st.WorkDir == "" {
		return fail(&Problem{Code: "folder", Title: "Choose a project folder.", Detail: "Agents work inside one folder on this laptop. Choose it to switch on."})
	}
	if err := settings.CheckFolder(st.WorkDir); err != nil {
		return fail(&Problem{Code: "folder", Title: "The project folder cannot be used.", Detail: capitalise(err.Error()) + ". Choose another folder."})
	}

	mode := st.Mode()
	ctx, stop := context.WithCancel(e.root)
	mgr, err := sessions.NewManager(ctx, e.sessionsDir(c.DeviceID), st.WorkDir, mode, e.cfg.Registry)
	if err != nil {
		stop()
		slog.Error("could not open saved sessions", "err", err)
		return fail(&Problem{Code: "storage", Title: "Saved sessions could not be opened.", Detail: "Check that your user folder is writable. Technical detail: " + applog.Redact(err.Error())})
	}

	done := make(chan struct{})
	e.mu.Lock()
	e.gen++
	gen := e.gen
	e.stopRun, e.runDone, e.mgr = stop, done, mgr
	e.mu.Unlock()
	e.update(func(s *State) { s.Phase, s.Problem = PhaseConnecting, nil })

	current := func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.gen == gen
	}
	onStatus := func(connected bool, err error) {
		if !current() {
			return
		}
		e.update(func(s *State) {
			if connected {
				s.Phase, s.Problem = PhaseOn, nil
			} else {
				s.Phase, s.Problem = PhaseConnecting, explain(err, "Not connected.")
			}
		})
	}

	go func() {
		defer close(done)
		power.KeepAwake(ctx)
		err := e.cfg.Dial(ctx, c.RelayURL, c.DeviceToken, e.cfg.Registry, mgr, onStatus)
		if errors.Is(err, link.ErrUnpaired) && current() {
			go e.removedFromAccount()
		}
	}()
	return nil
}

// disconnect stops the relay connection and waits for it. The caller holds ctl.
func (e *Engine) disconnect() {
	e.mu.Lock()
	e.gen++
	stop, done := e.stopRun, e.runDone
	e.stopRun, e.runDone, e.mgr = nil, nil, nil
	e.mu.Unlock()
	if stop == nil {
		return
	}
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		slog.Warn("the connection did not stop in time")
	}
}

// removedFromAccount handles the relay refusing our token: the laptop was
// removed on the website. The saved sign-in is useless, so it is deleted.
func (e *Engine) removedFromAccount() {
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.disconnect()
	e.mu.Lock()
	c := e.creds
	e.creds = nil
	e.mu.Unlock()
	if c == nil {
		return
	}
	_ = os.RemoveAll(filepath.Join(e.cfg.DataDir, "sessions"))
	if err := e.cfg.Creds.Delete(); err != nil {
		slog.Error("could not delete the saved sign-in", "err", err)
	}
	slog.Info("this laptop was removed from the account")
	e.update(func(s *State) {
		s.Phase, s.DeviceName, s.Working = PhaseSignedOut, "", 0
		s.Problem = &Problem{Code: "removed", Title: "This laptop was removed from your account.", Detail: "Someone removed it on the website. Sign in again to reconnect it."}
	})
}

// Close disconnects without changing any saved setting.
func (e *Engine) Close() {
	e.CancelSignIn()
	e.ctl.Lock()
	defer e.ctl.Unlock()
	e.disconnect()
}

// ---- Explaining errors ------------------------------------------------------------

func capitalise(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]-32*boolToByte(s[0] >= 'a' && s[0] <= 'z')) + s[1:]
}

func boolToByte(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// explain turns an error into something a person can act on. The technical
// text goes to the log; only safe, redacted detail is shown.
func explain(err error, title string) *Problem {
	if err == nil {
		return nil
	}
	slog.Warn(title, "err", err)

	var apiErr *pairing.APIError
	var dns *net.DNSError
	var netErr net.Error
	var certErr *x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var hostErr x509.HostnameError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status == 429:
		return &Problem{Code: "rate_limited", Title: title, Detail: "Too many attempts from this network. Wait a minute and try again."}
	case errors.As(err, &apiErr) && apiErr.Status >= 500:
		return &Problem{Code: "server", Title: title, Detail: "RCAgentX is having trouble right now. Try again in a few minutes."}
	case errors.As(err, &apiErr):
		return &Problem{Code: "refused", Title: title, Detail: apiErr.Message}
	case errors.As(err, &certErr), errors.As(err, &certInvalid), errors.As(err, &hostErr):
		return &Problem{Code: "tls", Title: title, Detail: "A secure connection could not be made. Check this laptop's date and time. On an office network, a security filter may be blocking RCAgentX."}
	case errors.As(err, &dns):
		return &Problem{Code: "offline", Title: title, Detail: "The RCAgentX server could not be found. Check this laptop's internet connection. It keeps trying by itself."}
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr):
		return &Problem{Code: "offline", Title: title, Detail: "The RCAgentX server did not answer. Check this laptop's internet connection. It keeps trying by itself."}
	default:
		return &Problem{Code: "unknown", Title: title, Detail: "It keeps trying by itself. Technical detail: " + applog.Redact(err.Error())}
	}
}
