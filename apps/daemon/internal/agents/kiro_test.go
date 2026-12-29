package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"rcagentx/packages/common/protocol"
)

func runKiro(t *testing.T, h *harness, req RunRequest) (string, error) {
	t.Helper()
	req.Prompt, req.WorkDir = secretPrompt, h.dir
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	k := NewKiro()
	k.launch = h.launch
	return k.Run(ctx, req, h.emit)
}

const (
	kiroAllowed   = `"result":{"outcome":{"optionId":"accept","outcome":"selected"}}`
	kiroRefused   = `"result":{"outcome":{"optionId":"reject","outcome":"selected"}}`
	kiroCancelled = `"result":{"outcome":{"outcome":"cancelled"}}`
)

func TestKiroTurnWithMessages(t *testing.T) {
	for _, mode := range []string{ModeReadOnly, ModeAcceptEdits, ModeAsk} {
		h := newHarness(t, "kiro", "messages")
		resume, err := runKiro(t, h, RunRequest{Mode: mode, Ask: h.answer(true)})
		if err != nil {
			t.Fatal(err)
		}
		if resume != "sess-new-0001" {
			t.Fatalf("conversation id to save: %q", resume)
		}
		// Fragments are joined into whole messages, split where a tool is
		// used; thoughts are not shown; the malformed lines were survived.
		got := h.texts(protocol.KindAssistant)
		if len(got) != 2 || got[0] != "Hello from Kiro" || got[1] != "Done." {
			t.Fatalf("%s: assistant messages: %q", mode, got)
		}
		h.mu.Lock()
		events := append([]seen(nil), h.events...)
		h.mu.Unlock()
		if len(events) != 3 || events[1] != (seen{protocol.KindTool, "main.go", "read"}) {
			t.Fatalf("%s: events: %+v", mode, events)
		}

		h.startedWith(`["acp"]`)
		log := h.logged()
		for _, want := range []string{
			`"jsonrpc":"2.0"`, `"method":"initialize"`, `"protocolVersion":1`,
			`"clientCapabilities":{"fs":{"readTextFile":false,"writeTextFile":false},"terminal":false}`,
			`"method":"session/new"`, `"mcpServers":[]`,
			`"method":"session/prompt","params":{"prompt":[{"text":"` + secretPrompt + `","type":"text"}],"sessionId":"sess-new-0001"}`,
		} {
			if !strings.Contains(log, want) {
				t.Errorf("Kiro was never sent %s\n%s", want, log)
			}
		}
	}
}

func TestKiroLongMessagesAreSplit(t *testing.T) {
	h := newHarness(t, "kiro", "long")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeReadOnly}); err != nil {
		t.Fatal(err)
	}
	got := h.texts(protocol.KindAssistant)
	total := 0
	for _, text := range got {
		if n := utf8.RuneCountInString(text); n > maxEventText {
			t.Fatalf("one message is %d characters, over the limit", n)
		}
		total += len(text)
	}
	if len(got) < 2 || total != maxEventText+20 {
		t.Fatalf("%d messages holding %d characters; text was lost or not split", len(got), total)
	}
}

func TestKiroAskShellCommand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		allow  bool
		answer string
	}{
		{"allowed", true, kiroAllowed},
		{"refused", false, kiroRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "kiro", "shell")
			if _, err := runKiro(t, h, RunRequest{Mode: ModeAsk, Ask: h.answer(tc.allow)}); err != nil {
				t.Fatal(err)
			}
			qs := h.questions()
			if len(qs) != 1 {
				t.Fatalf("questions: %+v", qs)
			}
			q := qs[0]
			if q.Tool != "execute" || q.Summary != "npm run test" {
				t.Fatalf("question: %+v", q)
			}
			for _, want := range []string{"Running: npm run test", "shell npm run test", `"command": "npm run test"`} {
				if !strings.Contains(q.Detail, want) {
					t.Errorf("the person is not shown %q:\n%s", want, q.Detail)
				}
			}
			if got := h.texts(protocol.KindAssistant); !contains(got, tc.answer) || !contains(got, `"id":7`) {
				t.Fatalf("Kiro was told %q, want %s for request 7", got, tc.answer)
			}
			if strings.Contains(h.logged(), "always") {
				t.Fatal(`an "always" choice was selected`)
			}
		})
	}
}

// What each mode answers to each kind of request when the person, if asked,
// would say yes.
func TestKiroModes(t *testing.T) {
	for _, tc := range []struct {
		mode, scenario string
		ask            bool // an Ask is available
		answer         string
		asked          int
	}{
		{ModeReadOnly, "shell", true, kiroRefused, 0},
		{ModeReadOnly, "edit", true, kiroRefused, 0},
		{ModeAcceptEdits, "edit", true, kiroAllowed, 0},
		{ModeAcceptEdits, "shell", true, kiroRefused, 0},
		{ModeAcceptEdits, "edit-outside", true, kiroRefused, 0},
		{ModeAcceptEdits, "edit-that-is-a-command", true, kiroRefused, 0},
		{ModeAcceptEdits, "edit-nowhere", true, kiroRefused, 0},
		{ModeAsk, "edit", true, kiroAllowed, 1},
		{ModeAsk, "edit-outside", true, kiroAllowed, 1},
		{ModeAsk, "shell", false, kiroRefused, 0}, // nobody to ask
		{ModeAsk, "edit", false, kiroRefused, 0},
		// Kiro offers no "this once" choice: nothing is allowed, nobody is asked.
		{ModeAsk, "always-only", true, kiroCancelled, 0},
		{ModeAcceptEdits, "always-only", true, kiroCancelled, 0},
		{ModeAsk, "no-reject", true, kiroAllowed, 1},
		{ModeReadOnly, "no-reject", true, kiroCancelled, 0},
		{"some-future-mode", "edit", true, kiroRefused, 0},
	} {
		h := newHarness(t, "kiro", tc.scenario)
		req := RunRequest{Mode: tc.mode}
		if tc.ask {
			req.Ask = h.answer(true)
		}
		if _, err := runKiro(t, h, req); err != nil {
			t.Fatal(err)
		}
		got := h.texts(protocol.KindAssistant)
		if !contains(got, tc.answer) {
			t.Errorf("%s, %s: Kiro was told %q, want %s", tc.mode, tc.scenario, got, tc.answer)
		}
		if n := len(h.questions()); n != tc.asked {
			t.Errorf("%s, %s: the person was asked %d times, want %d", tc.mode, tc.scenario, n, tc.asked)
		}
		if strings.Contains(h.logged(), `"optionId":"always`) {
			t.Errorf(`%s, %s: an "always" choice was selected`, tc.mode, tc.scenario)
		}
	}
}

func TestKiroAskFileChangeShowsWhatChanges(t *testing.T) {
	h := newHarness(t, "kiro", "edit")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeAsk, Ask: h.answer(false)}); err != nil {
		t.Fatal(err)
	}
	qs := h.questions()
	if len(qs) != 1 || qs[0].Tool != "edit" || !strings.HasSuffix(qs[0].Summary, "notes.txt") {
		t.Fatalf("questions: %+v", qs)
	}
	for _, want := range []string{"Editing notes.txt", "fs_write", `"content": "hello"`} {
		if !strings.Contains(qs[0].Detail, want) {
			t.Errorf("the person is not shown %q:\n%s", want, qs[0].Detail)
		}
	}
	if got := h.texts(protocol.KindAssistant); !contains(got, kiroRefused) || !contains(got, `"id":"p-1"`) {
		t.Fatalf("Kiro was told %q", got)
	}
}

func TestKiroOddPermissionRequestsAreRefused(t *testing.T) {
	h := newHarness(t, "kiro", "odd-permission")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeAsk, Ask: h.answer(true)}); err != nil {
		t.Fatal(err)
	}
	got := h.texts(protocol.KindAssistant)
	if len(got) != 1 || strings.Count(got[0], kiroCancelled) != 2 || len(h.questions()) != 0 {
		t.Fatalf("Kiro was told %q; questions %+v", got, h.questions())
	}
}

func TestKiroIsNeverServedFilesOrCommands(t *testing.T) {
	h := newHarness(t, "kiro", "client-requests")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeAcceptEdits, Ask: h.answer(true)}); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(h.texts(protocol.KindAssistant), "")
	// Four requests, four error replies, and the turn carried on to its end.
	if strings.Count(got, `"error":{"code":-32601,"message":"not supported"}`) != 4 || strings.Contains(got, `"result"`) {
		t.Fatalf("answers: %s", got)
	}
}

func TestKiroResumeDoesNotRepeatHistory(t *testing.T) {
	h := newHarness(t, "kiro", "messages")
	resume, err := runKiro(t, h, RunRequest{Mode: ModeAsk, ResumeID: "sess-saved-42", Ask: h.answer(true)})
	if err != nil || resume != "sess-saved-42" {
		t.Fatalf("resume id %q, err %v", resume, err)
	}
	h.mu.Lock()
	events := append([]seen(nil), h.events...)
	h.mu.Unlock()
	for _, e := range events {
		if strings.Contains(e.text, "OLD") {
			t.Fatalf("history replayed while loading was shown again: %+v", events)
		}
	}
	if len(events) != 3 {
		t.Fatalf("events: %+v", events)
	}
	log := h.logged()
	if !strings.Contains(log, `"method":"session/load","params":{"cwd":`) || !strings.Contains(log, `"sessionId":"sess-saved-42"`) ||
		strings.Contains(log, "session/new") {
		t.Fatalf("the saved conversation was not loaded:\n%s", log)
	}
	// A permission request replayed during the load is refused, not asked.
	if !strings.Contains(h.waitLogged("load-permission"), kiroRefused) || len(h.questions()) != 0 {
		t.Fatalf("a request made while loading was not refused:\n%s", log)
	}

	h = newHarness(t, "kiro", "messages")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeAsk, ResumeID: "x; rm -rf /"}); err == nil || h.logged() != "" {
		t.Fatalf("a saved id that is not an id was used: %v", err)
	}
}

func TestKiroStopMidTurnStopsTheProcess(t *testing.T) {
	h := newHarness(t, "kiro", "hang")
	ctx, cancel := context.WithCancel(context.Background())
	asked := make(chan struct{}, 1)
	done := make(chan error, 1)
	go func() {
		k := NewKiro()
		k.launch = h.launch
		_, err := k.Run(ctx, RunRequest{Prompt: "go", WorkDir: h.dir, Mode: ModeAsk, Ask: h.never(asked)}, h.emit)
		done <- err
	}()
	select {
	case <-asked:
	case <-time.After(15 * time.Second):
		t.Fatal("the question never arrived")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("stopping the turn did not return")
	}
	h.mustBeStopped()
	log := h.logged()
	// The waiting question was answered "cancelled" and Kiro was told to stop.
	if !strings.Contains(log, `"id":30,"result":{"outcome":{"outcome":"cancelled"}}`) ||
		!strings.Contains(log, `"method":"session/cancel","params":{"sessionId":"sess-new-0001"}`) {
		t.Fatalf("Kiro was not told the turn was cancelled:\n%s", log)
	}
	if got := h.texts(protocol.KindAssistant); len(got) != 1 || got[0] != "working" {
		t.Fatalf("what Kiro said before the stop was lost: %q", got)
	}
}

func TestKiroDyingWhileAQuestionWaitsRefuses(t *testing.T) {
	h := newHarness(t, "kiro", "crash")
	asked := make(chan struct{}, 1)
	_, err := runKiro(t, h, RunRequest{Mode: ModeAsk, Ask: h.never(asked)})
	if err == nil || !strings.Contains(err.Error(), "stopped unexpectedly") || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("err = %v", err)
	}
	if len(h.questions()) != 1 {
		t.Fatal("the question was never put, so its withdrawal was not tested")
	}
	if strings.Contains(h.logged(), `"optionId":"accept"`) {
		t.Fatal("the action was allowed")
	}
}

func TestKiroProblemsArePlainSentences(t *testing.T) {
	for _, scenario := range []string{"signed-out", "signed-out-other-code"} {
		h := newHarness(t, "kiro", scenario)
		if _, err := runKiro(t, h, RunRequest{Mode: ModeReadOnly}); err == nil || !strings.HasPrefix(err.Error(), NewKiro().notSignedIn()+" Kiro said: ") {
			t.Fatalf("%s: %v", scenario, err)
		}
	}
	h := newHarness(t, "kiro", "refusal")
	if _, err := runKiro(t, h, RunRequest{Mode: ModeReadOnly}); err == nil || !strings.Contains(err.Error(), "declined") {
		t.Fatalf("refusal: %v", err)
	}
}

func TestBothAreLabelledExperimental(t *testing.T) {
	reg := NewRegistry()
	for _, name := range []string{"codex", "kiro"} {
		a, ok := reg.Get(name)
		if !ok {
			t.Fatalf("%s is not registered", name)
		}
		info := a.Info(context.Background())
		if info.Available && info.Note != "Experimental." {
			t.Errorf("%s: note %q", name, info.Note)
		}
		if !info.Available && info.Note == "" {
			t.Errorf("%s: no note says why it cannot be used", name)
		}
	}
}
