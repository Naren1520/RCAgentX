package agents

import (
	"context"
	"strings"
	"testing"
	"time"

	"rcagentx/packages/common/protocol"
)

func runACP(t *testing.T, h *harness, a *ACP, req RunRequest) (string, error) {
	t.Helper()
	req.Prompt, req.WorkDir = secretPrompt, h.dir
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	a.launch = h.launch
	return a.Run(ctx, req, h.emit)
}

func plainACP() *ACP {
	return &ACP{Name: "x", Label: "Example", Binary: "example", SignIn: "Run `example login` there"}
}

func TestACPAgentActingWithoutAskingIsStopped(t *testing.T) {
	for _, mode := range []string{ModeReadOnly, ModeAcceptEdits, ModeAsk} {
		h := newHarness(t, "kiro", "acts-unasked")
		_, err := runACP(t, h, plainACP(), RunRequest{Mode: mode, Ask: h.answer(true)})
		if err == nil || !strings.Contains(err.Error(), "without asking first") {
			t.Fatalf("%s: a command run without asking was not stopped: %v", mode, err)
		}
		h.mustBeStopped()
	}
}

func TestACPUnaskedFileChangeIsStoppedUnlessChangesAreAllowed(t *testing.T) {
	for mode, stopped := range map[string]bool{ModeReadOnly: true, ModeAsk: true, ModeAcceptEdits: false} {
		h := newHarness(t, "kiro", "edits-unasked")
		_, err := runACP(t, h, plainACP(), RunRequest{Mode: mode, Ask: h.answer(true)})
		if got := err != nil && strings.Contains(err.Error(), "without asking first"); got != stopped {
			t.Fatalf("%s: stopped = %v, want %v (%v)", mode, got, stopped, err)
		}
	}
}

func TestACPActingAfterAskingIsFine(t *testing.T) {
	// Even when the answer was no: some agents report a refused action as done.
	for _, allow := range []bool{true, false} {
		h := newHarness(t, "kiro", "asks-then-acts")
		if _, err := runACP(t, h, plainACP(), RunRequest{Mode: ModeAsk, Ask: h.answer(allow)}); err != nil {
			t.Fatalf("allow=%v: %v", allow, err)
		}
		if got := h.texts(protocol.KindAssistant); !contains(got, "finished") {
			t.Fatalf("allow=%v: turn did not finish: %q", allow, got)
		}
	}
}

func TestACPWillNotRunAnAgentSetToActWithoutAsking(t *testing.T) {
	h := newHarness(t, "kiro", "free-mode")
	_, err := runACP(t, h, plainACP(), RunRequest{Mode: ModeAsk, Ask: h.answer(true)})
	if err == nil || !strings.Contains(err.Error(), "set to act without asking") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(h.logged(), "session/prompt") {
		t.Fatal("the prompt was sent anyway")
	}

	// An agent whose asking mode is known is switched to it instead.
	h = newHarness(t, "kiro", "free-mode")
	a := plainACP()
	a.AskMode = "default"
	if _, err := runACP(t, h, a, RunRequest{Mode: ModeReadOnly}); err != nil {
		t.Fatal(err)
	}
	log := h.logged()
	mode, prompt := strings.Index(log, `"method":"session/set_mode","params":{"modeId":"default","sessionId":"sess-new-0001"}`), strings.Index(log, "session/prompt")
	if mode < 0 || prompt < mode {
		t.Fatalf("the asking mode was not chosen before the prompt:\n%s", log)
	}
}

func TestACPConfirmsSignInOnlyWithTheNamedMethod(t *testing.T) {
	h := newHarness(t, "kiro", "messages")
	if _, err := runACP(t, h, plainACP(), RunRequest{Mode: ModeReadOnly}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(h.logged(), `"authenticate"`) {
		t.Fatal("authenticate was called though no method was named")
	}

	h = newHarness(t, "kiro", "messages")
	a := plainACP()
	a.Auth = "stored-login"
	if _, err := runACP(t, h, a, RunRequest{Mode: ModeReadOnly}); err != nil {
		t.Fatal(err)
	}
	log := h.logged()
	auth, created := strings.Index(log, `"method":"authenticate","params":{"methodId":"stored-login"}`), strings.Index(log, "session/new")
	if auth < 0 || created < auth {
		t.Fatalf("sign-in was not confirmed before the conversation:\n%s", log)
	}

	h = newHarness(t, "kiro", "auth-fails")
	a = plainACP()
	a.Auth = "stored-login"
	if _, err := runACP(t, h, a, RunRequest{Mode: ModeReadOnly}); err == nil || err.Error() != a.notSignedIn() {
		t.Fatalf("err = %v", err)
	}
}

func TestACPAgentThatCannotReopenSaysSo(t *testing.T) {
	h := newHarness(t, "kiro", "no-load")
	_, err := runACP(t, h, plainACP(), RunRequest{Mode: ModeReadOnly, ResumeID: "sess-old-0001"})
	if err == nil || !strings.Contains(err.Error(), "cannot reopen") || strings.Contains(h.logged(), "session/load") {
		t.Fatalf("err = %v", err)
	}
}

func TestACPAgentsAreWellFormedAndNeverToldToSkipAsking(t *testing.T) {
	banned := []string{"yolo", "auto-approve", "always-approve", "allow-all", "trust", "skip-permissions", "dangerously", "--yes", "--auto", "brave"}
	seen := map[string]bool{}
	for _, a := range append(acpAgents(), NewKiro()) {
		if a.Name == "" || a.Label == "" || a.Binary == "" || a.SignIn == "" || seen[a.Name] {
			t.Errorf("%+v: missing or repeated details", a)
		}
		seen[a.Name] = true
		for _, word := range append(append([]string{}, a.Args...), a.Env...) {
			for _, b := range banned {
				if strings.Contains(strings.ToLower(word), b) {
					t.Errorf("%s is started with %q", a.Name, word)
				}
			}
		}
	}
	reg := NewRegistry()
	for name := range seen {
		if _, ok := reg.Get(name); !ok {
			t.Errorf("%s is not registered", name)
		}
	}
}
