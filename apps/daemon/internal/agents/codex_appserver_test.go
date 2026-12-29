package agents

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"rcagentx/packages/common/protocol"
)

const secretPrompt = "please --dangerously-do-things; rm -rf ~"

func runCodex(t *testing.T, h *harness, req RunRequest) (string, error) {
	t.Helper()
	req.Prompt, req.WorkDir, req.Mode = secretPrompt, h.dir, ModeAsk
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return (&Codex{launch: h.launch}).Run(ctx, req, h.emit)
}

func TestCodexAskTurnWithMessages(t *testing.T) {
	h := newHarness(t, "codex", "messages")
	resume, err := runCodex(t, h, RunRequest{Ask: h.answer(true)})
	if err != nil {
		t.Fatal(err)
	}
	if resume != "thr_new_0001" {
		t.Fatalf("conversation id to save: %q", resume)
	}
	// The malformed and oversized lines in this script were survived.
	if got := h.texts(protocol.KindAssistant); len(got) != 1 || got[0] != "Hello from Codex" {
		t.Fatalf("assistant messages: %q", got)
	}
	if got := h.texts(protocol.KindTool); len(got) != 1 || got[0] != `ls -la "my dir"` {
		t.Fatalf("tool lines: %q", got)
	}
	if len(h.questions()) != 0 {
		t.Fatal("the person was asked something although nothing needed permission")
	}

	h.startedWith(`["app-server"]`)
	log := h.logged()
	for _, want := range []string{
		`"method":"initialize"`, `"clientInfo":{"name":"rcagentx"`, `{"method":"initialized"}`,
		`"method":"thread/start"`, `"approvalPolicy":"on-request"`, `"sandbox":"read-only"`,
		`"method":"turn/start"`, `"sandboxPolicy":{"type":"readOnly"}`, `"threadId":"thr_new_0001"`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("Codex was never sent %s\n%s", want, log)
		}
	}
	if strings.Contains(log, `"jsonrpc"`) || strings.Contains(log, `"model"`) {
		t.Errorf("Codex was sent a jsonrpc field or a model:\n%s", log)
	}
	if strings.Count(log, "rm -rf ~") != 1 {
		t.Errorf("the prompt should reach Codex once, inside the turn/start message:\n%s", log)
	}
}

func TestCodexAskCommand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		allow  bool
		answer string
	}{
		{"allowed", true, `"decision":"accept"`},
		{"refused", false, `"decision":"decline"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, "codex", "command")
			if _, err := runCodex(t, h, RunRequest{Ask: h.answer(tc.allow)}); err != nil {
				t.Fatal(err)
			}
			qs := h.questions()
			if len(qs) != 1 {
				t.Fatalf("questions: %+v", qs)
			}
			q := qs[0]
			if q.Tool != "shell" || q.Summary != "npm test" {
				t.Fatalf("question: %+v", q)
			}
			for _, want := range []string{"npm test", "/work/app", "needs the network", "registry.npmjs.org"} {
				if !strings.Contains(q.Detail, want) {
					t.Errorf("the person is not shown %q:\n%s", want, q.Detail)
				}
			}
			if got := h.texts(protocol.KindAssistant); !contains(got, tc.answer) || !contains(got, `"id":41`) {
				t.Fatalf("Codex was told %q, want %s for request 41", got, tc.answer)
			}
			if log := h.logged(); strings.Contains(log, "acceptForSession") || strings.Contains(log, "Amendment") {
				t.Fatalf("a standing permission was granted:\n%s", log)
			}
		})
	}
}

func TestCodexAskCommandKnownOnlyFromItsItem(t *testing.T) {
	h := newHarness(t, "codex", "command-from-item")
	if _, err := runCodex(t, h, RunRequest{Ask: h.answer(true)}); err != nil {
		t.Fatal(err)
	}
	qs := h.questions()
	if len(qs) != 1 || qs[0].Summary != "git push" || !strings.Contains(qs[0].Detail, "/work/repo") {
		t.Fatalf("questions: %+v", qs)
	}
}

func TestCodexAskFileChangeShowsTheDiff(t *testing.T) {
	h := newHarness(t, "codex", "filechange")
	if _, err := runCodex(t, h, RunRequest{Ask: h.answer(true)}); err != nil {
		t.Fatal(err)
	}
	qs := h.questions()
	if len(qs) != 1 {
		t.Fatalf("questions: %+v", qs)
	}
	q := qs[0]
	if q.Tool != "edit" || q.Summary != "2 files: src/a.go, src/b.go" {
		t.Fatalf("question: %+v", q)
	}
	for _, want := range []string{"update src/a.go", "add src/b.go", "-old line", "+new line", "+package b", "tidy up"} {
		if !strings.Contains(q.Detail, want) {
			t.Errorf("the person is not shown %q:\n%s", want, q.Detail)
		}
	}
	// The request had a text id; the answer must carry the same one.
	if got := h.texts(protocol.KindAssistant); !contains(got, `"decision":"accept"`) || !contains(got, `"id":"req-7"`) {
		t.Fatalf("Codex was told %q", got)
	}
}

func TestCodexWithNobodyToAskRefuses(t *testing.T) {
	for _, scenario := range []string{"command", "filechange"} {
		h := newHarness(t, "codex", scenario)
		if _, err := runCodex(t, h, RunRequest{Ask: nil}); err != nil {
			t.Fatal(err)
		}
		if got := h.texts(protocol.KindAssistant); !contains(got, `"decision":"decline"`) {
			t.Fatalf("%s: Codex was told %q", scenario, got)
		}
	}
}

func TestCodexRequestsThatAreNeverGranted(t *testing.T) {
	h := newHarness(t, "codex", "never-granted")
	if _, err := runCodex(t, h, RunRequest{Ask: h.answer(true)}); err != nil {
		t.Fatal(err)
	}
	if qs := h.questions(); len(qs) != 0 {
		t.Fatalf("the person was asked about a request that cannot be shown honestly: %+v", qs)
	}
	got := h.texts(protocol.KindAssistant)
	if len(got) != 9 {
		t.Fatalf("every request must be answered and the turn must carry on; got %d answers: %q", len(got), got)
	}
	for i, want := range []string{
		`"code":-32601`, `"code":-32601`, `"action":"decline"`, `"code":-32601`,
		`"decision":"decline"`, `"decision":"decline"`, `"decision":"decline"`, `"decision":"decline"`, `"decision":"decline"`,
	} {
		if !strings.Contains(got[i], want) || strings.Contains(got[i], "accept") {
			t.Errorf("answer %d: %s, want %s", i, got[i], want)
		}
	}
}

func TestCodexAskResumeUsesTheSavedConversation(t *testing.T) {
	h := newHarness(t, "codex", "messages")
	resume, err := runCodex(t, h, RunRequest{ResumeID: "thr_saved_1234", Ask: h.answer(true)})
	if err != nil || resume != "thr_saved_1234" {
		t.Fatalf("resume id %q, err %v", resume, err)
	}
	log := h.logged()
	if !strings.Contains(log, `"method":"thread/resume","params":{"excludeTurns":true,"threadId":"thr_saved_1234"}`) ||
		strings.Contains(log, "thread/start") {
		t.Fatalf("the saved conversation was not resumed:\n%s", log)
	}

	h = newHarness(t, "codex", "messages")
	if _, err := runCodex(t, h, RunRequest{ResumeID: "../../etc/passwd"}); err == nil || h.logged() != "" {
		t.Fatalf("a saved id that is not an id was used: %v", err)
	}
}

func TestCodexStopMidTurnStopsTheProcess(t *testing.T) {
	h := newHarness(t, "codex", "hang")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := (&Codex{launch: h.launch}).Run(ctx, RunRequest{Prompt: "go", WorkDir: h.dir, Mode: ModeAsk}, h.emit)
		done <- err
	}()
	h.waitLogged("port ")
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
	if log := h.logged(); !strings.Contains(log, `"method":"turn/interrupt","params":{"threadId":"thr_new_0001","turnId":"turn_1"}`) {
		t.Fatalf("Codex was not asked to interrupt the turn:\n%s", log)
	}
}

func TestCodexDyingWhileAQuestionWaitsRefuses(t *testing.T) {
	h := newHarness(t, "codex", "crash")
	asked := make(chan struct{}, 1)
	_, err := runCodex(t, h, RunRequest{Ask: h.never(asked)})
	if err == nil || !strings.Contains(err.Error(), "stopped unexpectedly") || !strings.Contains(err.Error(), "out of memory") {
		t.Fatalf("err = %v", err)
	}
	if len(h.questions()) != 1 {
		t.Fatal("the question was never put, so its withdrawal was not tested")
	}
	if strings.Contains(h.logged(), "accept") {
		t.Fatal("the action was allowed")
	}
}

func TestCodexProblemsArePlainSentences(t *testing.T) {
	h := newHarness(t, "codex", "old")
	_, err := runCodex(t, h, RunRequest{})
	if err == nil || !strings.Contains(err.Error(), "Update Codex on this laptop") || !strings.Contains(err.Error(), "unrecognized subcommand") {
		t.Fatalf("too old: %v", err)
	}

	h = newHarness(t, "codex", "failed")
	if _, err = runCodex(t, h, RunRequest{}); err == nil || err.Error() != "the model is overloaded" {
		t.Fatalf("failed turn: %v", err)
	}
}

func TestReadLineSkipsLinesThatAreTooLong(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader("short\n"+strings.Repeat("x", 500)+"\n  next \nlast"), 16)
	var got []string
	for {
		line, ok, err := readLine(r, 100)
		if ok {
			got = append(got, string(line))
		} else if len(line) != 0 {
			t.Fatal("part of an oversized line was kept")
		}
		if err != nil {
			break
		}
	}
	if strings.Join(got, "|") != "short|next|last" {
		t.Fatalf("lines: %q", got)
	}
}
