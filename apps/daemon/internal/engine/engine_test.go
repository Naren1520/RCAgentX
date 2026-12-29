package engine

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/creds"
	"rcagentx/apps/daemon/internal/link"
	"rcagentx/apps/daemon/internal/pairing"
	"rcagentx/apps/daemon/internal/sessions"
)

const token = "rcd_test-token-0123456789"

type memVault struct {
	mu   sync.Mutex
	data map[string]string
}

func (v *memVault) Set(a, s string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.data[a] = s
	return nil
}

func (v *memVault) Get(a string) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if s, ok := v.data[a]; ok {
		return s, nil
	}
	return "", errors.New("not found")
}

func (v *memVault) Delete(a string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.data, a)
	return nil
}

// fakeServer stands in for the API: approve lets a waiting sign-in through.
type fakeServer struct {
	approve chan error
	mu      sync.Mutex
	revoked []string
}

func (f *fakeServer) Begin(context.Context, string, string) (pairing.Start, error) {
	return pairing.Start{Code: "ABCD2345", VerifyURLComplete: "https://app.example.com/pair?code=ABCD2345", ExpiresIn: 600, Interval: 1}, nil
}

func (f *fakeServer) Wait(ctx context.Context, _ pairing.Start) (pairing.Approved, error) {
	select {
	case err := <-f.approve:
		if err != nil {
			return pairing.Approved{}, err
		}
		return pairing.Approved{Status: "approved", DeviceID: "dev-1", DeviceToken: token}, nil
	case <-ctx.Done():
		return pairing.Approved{}, ctx.Err()
	}
}

func (f *fakeServer) RevokeSelf(_ context.Context, t string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, t)
	return nil
}

// fakeRelay records connections and lets a test end one as "removed".
type fakeRelay struct {
	mu      sync.Mutex
	dials   int
	tokens  []string
	unpair  chan struct{}
	stopped chan struct{}
}

func (r *fakeRelay) dial(ctx context.Context, _, tok string, _ *agents.Registry, _ *sessions.Manager, onStatus func(bool, error)) error {
	r.mu.Lock()
	r.dials++
	r.tokens = append(r.tokens, tok)
	r.mu.Unlock()
	onStatus(true, nil)
	select {
	case <-ctx.Done():
		r.stopped <- struct{}{}
		return nil
	case <-r.unpair:
		return link.ErrUnpaired
	}
}

type fixture struct {
	e      *Engine
	server *fakeServer
	relay  *fakeRelay
	vault  *memVault
	dir    string
	work   string
}

func setup(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		server: &fakeServer{approve: make(chan error, 1)},
		relay:  &fakeRelay{unpair: make(chan struct{}), stopped: make(chan struct{}, 8)},
		vault:  &memVault{data: map[string]string{}},
		dir:    t.TempDir(),
		work:   t.TempDir(),
	}
	f.e = f.open(t)
	return f
}

// open builds an engine over the fixture's storage, as a restart would.
func (f *fixture) open(t *testing.T) *Engine {
	t.Helper()
	e, err := New(Config{
		APIURL: "http://localhost:1", RelayURL: "ws://localhost:1", DataDir: f.dir,
		Creds: creds.NewStore(f.dir, f.vault), Pairing: f.server, Dial: f.relay.dial,
		Registry: agents.NewRegistryWith(nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { e.Close(); cancel() })
	e.Start(ctx)
	return e
}

func waitFor(t *testing.T, e *Engine, what string, ok func(State) bool) State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := e.State()
		if ok(s) {
			return s
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; state: %+v, problem: %+v", what, s, s.Problem)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func phase(p Phase) func(State) bool { return func(s State) bool { return s.Phase == p } }

func (f *fixture) signIn(t *testing.T) {
	t.Helper()
	s, err := f.e.SignIn("Test laptop")
	if err != nil || s.Phase != PhaseSigningIn || s.Code != "ABCD2345" || !strings.Contains(s.VerifyURL, "code=ABCD2345") {
		t.Fatalf("SignIn = %+v, %v", s, err)
	}
	f.server.approve <- nil
}

func TestSignInThenChooseFolderConnects(t *testing.T) {
	f := setup(t)
	if s := f.e.State(); s.Phase != PhaseSignedOut {
		t.Fatalf("fresh install should be signed out, got %s", s.Phase)
	}
	f.signIn(t)

	// Signed in, but there is no folder yet, so it must not connect.
	s := waitFor(t, f.e, "sign-in to finish", func(s State) bool { return s.Phase == PhaseOff && s.Problem != nil })
	if s.Problem.Code != "folder" || s.Code != "" || s.VerifyURL != "" {
		t.Fatalf("want a folder prompt and the code cleared, got %+v / %+v", s, s.Problem)
	}
	if f.relay.dials != 0 {
		t.Fatal("connected without a project folder")
	}

	if _, err := f.e.SetFolder(f.work); err != nil {
		t.Fatal(err)
	}
	s = waitFor(t, f.e, "connection", phase(PhaseOn))
	if s.Folder != filepath.Clean(f.work) || s.Permission != "read-only" || s.Problem != nil {
		t.Fatalf("unexpected state %+v", s)
	}
	if f.relay.tokens[0] != token {
		t.Fatal("connected with the wrong token")
	}

	// The token is in the vault, not in any file, and not in the UI state.
	if f.vault.data["dev-1"] != token {
		t.Fatal("token not in the vault")
	}
	raw, _ := json.Marshal(s)
	file, _ := os.ReadFile(filepath.Join(f.dir, "credentials.json"))
	settingsFile, _ := os.ReadFile(filepath.Join(f.dir, "settings.json"))
	for name, text := range map[string]string{"state": string(raw), "credentials.json": string(file), "settings.json": string(settingsFile)} {
		if strings.Contains(text, "rcd_") {
			t.Fatalf("%s contains the token: %s", name, text)
		}
	}
}

func TestSwitchOffDisconnectsAndStaysOffAfterRestart(t *testing.T) {
	f := setup(t)
	f.signIn(t)
	waitFor(t, f.e, "sign-in", phase(PhaseOff))
	_, _ = f.e.SetFolder(f.work)
	waitFor(t, f.e, "connection", phase(PhaseOn))

	if s, err := f.e.SetEnabled(false); err != nil || s.Phase != PhaseOff {
		t.Fatalf("SetEnabled(false) = %+v, %v", s, err)
	}
	select {
	case <-f.relay.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("switching off left the connection open")
	}

	dials := f.relay.dials
	f.e.Close()
	restarted := f.open(t)
	time.Sleep(50 * time.Millisecond)
	if s := restarted.State(); s.Phase != PhaseOff || f.relay.dials != dials {
		t.Fatalf("a restart reconnected a laptop that was switched off: %+v", s)
	}

	// Switched back on, it reconnects, and a restart then reconnects by itself.
	if _, err := restarted.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, restarted, "reconnection", phase(PhaseOn))
	restarted.Close()
	waitFor(t, f.open(t), "connection after restart", phase(PhaseOn))
}

func TestRemovedOnTheWebsiteSignsOutAndDeletesTranscripts(t *testing.T) {
	f := setup(t)
	f.signIn(t)
	waitFor(t, f.e, "sign-in", phase(PhaseOff))
	_, _ = f.e.SetFolder(f.work)
	waitFor(t, f.e, "connection", phase(PhaseOn))
	transcripts := filepath.Join(f.dir, "sessions", "dev-1")
	if err := os.WriteFile(filepath.Join(transcripts, "old.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	close(f.relay.unpair)
	s := waitFor(t, f.e, "sign-out", phase(PhaseSignedOut))
	if s.Problem == nil || s.Problem.Code != "removed" {
		t.Fatalf("want a 'removed' explanation, got %+v", s.Problem)
	}
	if _, err := os.Stat(transcripts); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("transcripts were kept after the laptop was removed")
	}
	if len(f.vault.data) != 0 {
		t.Fatal("the token was kept after the laptop was removed")
	}
}

func TestSignOutRevokesOnTheServerAndClearsEverything(t *testing.T) {
	f := setup(t)
	f.signIn(t)
	waitFor(t, f.e, "sign-in", phase(PhaseOff))
	_, _ = f.e.SetFolder(f.work)
	waitFor(t, f.e, "connection", phase(PhaseOn))

	s := f.e.SignOut()
	if s.Phase != PhaseSignedOut || s.Problem != nil || s.DeviceName != "" {
		t.Fatalf("SignOut = %+v / %+v", s, s.Problem)
	}
	if len(f.server.revoked) != 1 || f.server.revoked[0] != token {
		t.Fatalf("the server was not told to end access: %v", f.server.revoked)
	}
	if len(f.vault.data) != 0 {
		t.Fatal("token left in the vault")
	}
	if _, err := os.Stat(filepath.Join(f.dir, "sessions", "dev-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("transcripts left behind")
	}
	if _, err := f.e.SetEnabled(true); err == nil {
		t.Fatal("could switch on while signed out")
	}
}

func TestExpiredAndCancelledSignIn(t *testing.T) {
	f := setup(t)
	if _, err := f.e.SignIn("Test laptop"); err != nil {
		t.Fatal(err)
	}
	f.server.approve <- pairing.ErrExpired
	s := waitFor(t, f.e, "expiry", func(s State) bool { return s.Phase == PhaseSignedOut && s.Problem != nil })
	if s.Problem.Code != "code_expired" || s.Code != "" {
		t.Fatalf("got %+v", s.Problem)
	}

	if _, err := f.e.SignIn("Test laptop"); err != nil {
		t.Fatal(err)
	}
	f.e.CancelSignIn()
	s = waitFor(t, f.e, "cancel", phase(PhaseSignedOut))
	if s.Problem != nil {
		t.Fatalf("cancelling is not a problem, got %+v", s.Problem)
	}
}

func TestBadFolderIsExplained(t *testing.T) {
	f := setup(t)
	f.signIn(t)
	waitFor(t, f.e, "sign-in", phase(PhaseOff))
	_, err := f.e.SetFolder(filepath.Join(f.work, "missing"))
	var p *Problem
	if !errors.As(err, &p) || p.Code != "folder" || !strings.Contains(p.Detail, "no longer exists") {
		t.Fatalf("got %v", err)
	}
}
