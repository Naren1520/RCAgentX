package sessions

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/packages/common/protocol"
)

// fakeAgent answers once the test releases it.
type fakeAgent struct {
	release chan struct{}
	fail    error
}

func (f *fakeAgent) Info(context.Context) protocol.Agent {
	return protocol.Agent{Name: "fake", Label: "Fake", Available: true}
}

func (f *fakeAgent) Run(ctx context.Context, req agents.RunRequest, emit agents.Emit) (string, error) {
	emit(protocol.KindAssistant, "echo: "+req.Prompt, "")
	select {
	case <-f.release:
		return "resume-1", f.fail
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

type recorder struct {
	mu      sync.Mutex
	updates []protocol.Session
}

func (r *recorder) notify(typ string, payload any) {
	if s, ok := payload.(protocol.Session); ok && typ == protocol.TypeSessionUpdated {
		r.mu.Lock()
		r.updates = append(r.updates, s)
		r.mu.Unlock()
	}
}

func (r *recorder) waitStatus(t *testing.T, status string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		n := len(r.updates)
		ok := n > 0 && r.updates[n-1].Status == status
		r.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("session never reached status %q", status)
}

func newManager(t *testing.T, agent agents.Adapter) (*Manager, *recorder, string) {
	t.Helper()
	dir := t.TempDir()
	reg := agents.NewRegistryWith(map[string]agents.Adapter{"fake": agent})
	m, err := NewManager(context.Background(), dir, dir, agents.ModeReadOnly, reg)
	if err != nil {
		t.Fatal(err)
	}
	rec := &recorder{}
	m.SetNotify(rec.notify)
	return m, rec, dir
}

func TestPromptLifecycleAndPersistence(t *testing.T) {
	agent := &fakeAgent{release: make(chan struct{})}
	m, rec, dir := newManager(t, agent)

	s, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "  hello  "})
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != protocol.StatusRunning || s.Title != "hello" {
		t.Fatalf("unexpected session %+v", s)
	}

	// A second prompt while the agent is working is refused.
	var ue *Error
	if _, err := m.Prompt(protocol.SessionPrompt{SessionID: s.ID, Text: "again"}); !errors.As(err, &ue) || ue.Code != "busy" {
		t.Fatalf("want busy error, got %v", err)
	}

	close(agent.release)
	rec.waitStatus(t, protocol.StatusIdle)

	h, err := m.History(s.ID)
	if err != nil {
		t.Fatal(err)
	}
	kinds := []string{}
	for _, e := range h.Events {
		kinds = append(kinds, e.Kind)
	}
	want := []string{protocol.KindUser, protocol.KindAssistant, protocol.KindResult}
	if len(kinds) != len(want) {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] || h.Events[i].Seq != i+1 {
			t.Fatalf("events = %v, want %v with sequential seq", kinds, want)
		}
	}

	// A restarted daemon sees the same session and can resume it.
	reg := agents.NewRegistryWith(map[string]agents.Adapter{"fake": agent})
	m2, err := NewManager(context.Background(), dir, dir, agents.ModeReadOnly, reg)
	if err != nil {
		t.Fatal(err)
	}
	if list := m2.List(); len(list) != 1 || list[0].ID != s.ID || list[0].Status != protocol.StatusIdle {
		t.Fatalf("reloaded sessions = %+v", list)
	}
}

func TestStopAndFailure(t *testing.T) {
	agent := &fakeAgent{release: make(chan struct{})}
	m, rec, _ := newManager(t, agent)

	s, err := m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "long task"})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(s.ID); err != nil {
		t.Fatal(err)
	}
	rec.waitStatus(t, protocol.StatusIdle)

	failing := &fakeAgent{release: make(chan struct{}), fail: errors.New("agent blew up")}
	m, rec, _ = newManager(t, failing)
	s, err = m.Prompt(protocol.SessionPrompt{Agent: "fake", Text: "do it"})
	if err != nil {
		t.Fatal(err)
	}
	close(failing.release)
	rec.waitStatus(t, protocol.StatusFailed)
	h, _ := m.History(s.ID)
	if last := h.Events[len(h.Events)-1]; last.Kind != protocol.KindError || last.Text != "agent blew up" {
		t.Fatalf("last event = %+v", last)
	}
}

func TestRejectsBadInput(t *testing.T) {
	m, _, _ := newManager(t, &fakeAgent{release: make(chan struct{})})
	cases := []protocol.SessionPrompt{
		{Agent: "fake", Text: "   "},
		{Agent: "nope", Text: "hi"},
		{SessionID: "missing", Text: "hi"},
	}
	for _, c := range cases {
		var ue *Error
		if _, err := m.Prompt(c); !errors.As(err, &ue) {
			t.Fatalf("prompt %+v: want a user-facing error, got %v", c, err)
		}
	}
}
