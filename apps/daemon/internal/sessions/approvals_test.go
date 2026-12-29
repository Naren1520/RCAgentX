package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/approvals"
	"rcagentx/packages/common/protocol"
)

// askingAgent behaves like Claude Code in "ask" mode: it puts one permission
// question to the approvals endpoint it was given and reports the answer.
type askingAgent struct {
	gotEndpoint chan *agents.Approval
	behavior    chan string
}

func (a *askingAgent) Info(context.Context) protocol.Agent {
	return protocol.Agent{Name: "fake", Label: "Fake", Available: true}
}

func (a *askingAgent) Run(ctx context.Context, req agents.RunRequest, _ agents.Emit) (string, error) {
	a.gotEndpoint <- req.Approval
	if req.Approval == nil {
		return "", nil
	}
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"approve","arguments":{"tool_name":"Bash","input":{"command":"rm -rf build"}}}}`
	r, _ := http.NewRequestWithContext(ctx, http.MethodPost, req.Approval.URL, bytes.NewBufferString(body))
	r.Header.Set("Authorization", "Bearer "+req.Approval.Token)
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || len(out.Result.Content) != 1 {
		return "", err
	}
	var d struct {
		Behavior string `json:"behavior"`
	}
	_ = json.Unmarshal([]byte(out.Result.Content[0].Text), &d)
	a.behavior <- d.Behavior
	return "", nil
}

func askManager(t *testing.T, mode string) (*Manager, *askingAgent, chan any) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	agent := &askingAgent{gotEndpoint: make(chan *agents.Approval, 1), behavior: make(chan string, 1)}
	dir := t.TempDir()
	m, err := NewManager(ctx, dir, dir, mode, agents.NewRegistryWith(map[string]agents.Adapter{"fake": agent}))
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan any, 32)
	m.SetNotify(func(typ string, payload any) {
		if typ == protocol.TypePermissionRequest || typ == protocol.TypePermissionResolved {
			seen <- payload
		}
	})
	return m, agent, seen
}

func next[T any](t *testing.T, ch chan any) T {
	t.Helper()
	select {
	case v := <-ch:
		typed, ok := v.(T)
		if !ok {
			t.Fatalf("unexpected message %T", v)
		}
		return typed
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a message")
	}
	panic("unreachable")
}

func wait(t *testing.T, ch chan string) string {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal("the agent never got an answer")
	}
	return ""
}

func TestAskModeAllowAndRefuse(t *testing.T) {
	for _, tc := range []struct {
		allow         bool
		behavior, out string
		line          string
	}{
		{true, "allow", protocol.OutcomeAllowed, "Allowed Bash: rm -rf build"},
		{false, "deny", protocol.OutcomeDenied, "Refused Bash: rm -rf build"},
	} {
		m, agent, seen := askManager(t, agents.ModeAsk)
		meta, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "clean up"})
		if err != nil {
			t.Fatal(err)
		}
		if ep := <-agent.gotEndpoint; ep == nil || !strings.HasPrefix(ep.URL, "http://127.0.0.1:") {
			t.Fatalf("the agent was not given a local approvals endpoint: %+v", ep)
		}
		req := next[protocol.PermissionRequest](t, seen)
		if req.SessionID != meta.ID || req.Tool != "Bash" || req.Summary != "rm -rf build" || !strings.Contains(req.Detail, "rm -rf build") {
			t.Fatalf("request: %+v", req)
		}
		hist, _ := m.History(meta.ID)
		if len(hist.Waiting) != 1 || hist.Session.Waiting != 1 {
			t.Fatalf("a browser opening the session would not see the question: %+v", hist)
		}

		// An answer for the wrong session changes nothing.
		if err := m.Decide(protocol.PermissionDecision{ID: req.ID, SessionID: "other", Allow: true}); err == nil {
			t.Fatal("an answer naming another session was accepted")
		}
		if err := m.Decide(protocol.PermissionDecision{ID: req.ID, SessionID: meta.ID, Allow: tc.allow}); err != nil {
			t.Fatal(err)
		}
		if got := wait(t, agent.behavior); got != tc.behavior {
			t.Fatalf("agent was told %q, want %q", got, tc.behavior)
		}
		if res := next[protocol.PermissionResolved](t, seen); res.ID != req.ID || res.Outcome != tc.out {
			t.Fatalf("resolved: %+v", res)
		}
		// A second answer comes too late.
		if err := m.Decide(protocol.PermissionDecision{ID: req.ID, SessionID: meta.ID, Allow: true}); err == nil {
			t.Fatal("a question could be answered twice")
		}
		hist, _ = m.History(meta.ID)
		found := false
		for _, e := range hist.Events {
			found = found || (e.Kind == protocol.KindApproval && e.Text == tc.line)
		}
		if !found || len(hist.Waiting) != 0 || hist.Session.Waiting != 0 {
			t.Fatalf("transcript does not record %q, or the question is still open: %+v", tc.line, hist)
		}
		settle(t, m)
	}
}

func TestStoppingTheTurnRefusesWhatIsWaiting(t *testing.T) {
	m, agent, seen := askManager(t, agents.ModeAsk)
	meta, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "clean up"})
	if err != nil {
		t.Fatal(err)
	}
	<-agent.gotEndpoint
	req := next[protocol.PermissionRequest](t, seen)
	if err := m.Stop(meta.ID); err != nil {
		t.Fatal(err)
	}
	if res := next[protocol.PermissionResolved](t, seen); res.ID != req.ID || res.Outcome != protocol.OutcomeExpired {
		t.Fatalf("resolved: %+v", res)
	}
	settle(t, m)
}

// settle waits for every turn to finish, so nothing is still being saved
// when the test's folder is removed.
func settle(t *testing.T, m *Manager) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); m.Running() > 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the turn never finished")
		}
	}
}

func TestOtherModesNeverOfferApprovals(t *testing.T) {
	for _, mode := range []string{agents.ModeReadOnly, agents.ModeAcceptEdits} {
		m, agent, _ := askManager(t, mode)
		if _, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "hello"}); err != nil {
			t.Fatal(err)
		}
		if ep := <-agent.gotEndpoint; ep != nil {
			t.Fatalf("%s: the agent was given an approvals endpoint", mode)
		}
		if err := m.Decide(protocol.PermissionDecision{ID: "x", SessionID: "y", Allow: true}); err == nil {
			t.Fatalf("%s: an answer was accepted with nothing waiting", mode)
		}
		settle(t, m)
	}
}

// directAgent behaves like the Codex and Kiro adapters in "ask" mode: it puts
// its question straight to the Ask it was given, with its own wording.
type directAgent struct {
	hadAsk  chan bool
	allowed chan bool
}

func (a *directAgent) Info(context.Context) protocol.Agent {
	return protocol.Agent{Name: "fake", Label: "Fake", Available: true}
}

func (a *directAgent) Run(ctx context.Context, req agents.RunRequest, _ agents.Emit) (string, error) {
	a.hadAsk <- req.Ask != nil
	if req.Ask == nil {
		return "", nil
	}
	answer := req.Ask(ctx, approvals.Question{
		SessionID: "someone-else", // an adapter cannot ask about another session
		Tool:      "edit", Summary: "src/a.go", Detail: "Files:\n  update src/a.go\n\n-old\n+new",
	})
	a.allowed <- answer.Allow
	return "", nil
}

func directManager(t *testing.T, mode string) (*Manager, *directAgent, chan any) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	agent := &directAgent{hadAsk: make(chan bool, 1), allowed: make(chan bool, 1)}
	dir := t.TempDir()
	m, err := NewManager(ctx, dir, dir, mode, agents.NewRegistryWith(map[string]agents.Adapter{"fake": agent}))
	if err != nil {
		t.Fatal(err)
	}
	seen := make(chan any, 32)
	m.SetNotify(func(typ string, payload any) {
		if typ == protocol.TypePermissionRequest || typ == protocol.TypePermissionResolved {
			seen <- payload
		}
	})
	return m, agent, seen
}

// A question asked directly by an adapter waits in the same place, looks the
// same on the phone and is answered the same way as one from Claude Code.
func TestAdaptersThatAskDirectlyUseTheSameQuestions(t *testing.T) {
	for _, tc := range []struct {
		allow bool
		out   string
		line  string
	}{
		{true, protocol.OutcomeAllowed, "Allowed edit: src/a.go"},
		{false, protocol.OutcomeDenied, "Refused edit: src/a.go"},
	} {
		m, agent, seen := directManager(t, agents.ModeAsk)
		meta, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "tidy up"})
		if err != nil {
			t.Fatal(err)
		}
		if !<-agent.hadAsk {
			t.Fatal("in ask mode the adapter was given nobody to ask")
		}
		req := next[protocol.PermissionRequest](t, seen)
		if req.SessionID != meta.ID || req.Tool != "edit" || req.Summary != "src/a.go" || !strings.Contains(req.Detail, "+new") {
			t.Fatalf("request: %+v", req)
		}
		if left := time.Until(req.ExpiresAt); left <= 0 || left > approvals.AnswerWithin {
			t.Fatalf("the question expires in %v", left)
		}
		hist, _ := m.History(meta.ID)
		if len(hist.Waiting) != 1 || hist.Waiting[0].ID != req.ID || hist.Session.Waiting != 1 {
			t.Fatalf("a browser opening the session would not see the question: %+v", hist)
		}
		if err := m.Decide(protocol.PermissionDecision{ID: req.ID, SessionID: meta.ID, Allow: tc.allow}); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-agent.allowed:
			if got != tc.allow {
				t.Fatalf("the adapter was told %v, want %v", got, tc.allow)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("the adapter never got an answer")
		}
		if res := next[protocol.PermissionResolved](t, seen); res.ID != req.ID || res.Outcome != tc.out {
			t.Fatalf("resolved: %+v", res)
		}
		settle(t, m)
		hist, _ = m.History(meta.ID)
		found := false
		for _, e := range hist.Events {
			found = found || (e.Kind == protocol.KindApproval && e.Text == tc.line)
		}
		if !found || len(hist.Waiting) != 0 || hist.Session.Waiting != 0 {
			t.Fatalf("transcript does not record %q, or the question is still open: %+v", tc.line, hist)
		}
	}
}

func TestStoppingRefusesAQuestionAskedDirectly(t *testing.T) {
	m, agent, seen := directManager(t, agents.ModeAsk)
	meta, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "tidy up"})
	if err != nil {
		t.Fatal(err)
	}
	<-agent.hadAsk
	req := next[protocol.PermissionRequest](t, seen)
	if err := m.Stop(meta.ID); err != nil {
		t.Fatal(err)
	}
	if res := next[protocol.PermissionResolved](t, seen); res.ID != req.ID || res.Outcome != protocol.OutcomeExpired {
		t.Fatalf("resolved: %+v", res)
	}
	if <-agent.allowed {
		t.Fatal("a stopped turn's question was answered yes")
	}
	settle(t, m)
}

func TestOtherModesGiveAdaptersNobodyToAsk(t *testing.T) {
	for _, mode := range []string{agents.ModeReadOnly, agents.ModeAcceptEdits} {
		m, agent, _ := directManager(t, mode)
		if _, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "hello"}); err != nil {
			t.Fatal(err)
		}
		if <-agent.hadAsk {
			t.Fatalf("%s: the adapter was given a way to ask", mode)
		}
		settle(t, m)
	}
}
