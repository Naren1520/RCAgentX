// Package sessions owns the conversations with agents on this laptop. The
// transcripts are stored here, on the laptop, and nowhere else: the relay
// only passes messages through.
package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/approvals"
	"rcagentx/packages/common/protocol"
)

const (
	maxPromptBytes = 32 * 1024
	maxEvents      = 2000
	maxRunning     = 4
	maxSessions    = 200
	// maxWaiting bounds the questions one session can have open at once.
	maxWaiting = 8
	maxDetail  = 4000
)

// Error is a failure that should be shown to the person on the phone.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

func userErr(code, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...)}
}

type session struct {
	Meta     protocol.Session `json:"meta"`
	ResumeID string           `json:"resume_id"`
	Events   []protocol.Event `json:"events"`
	NextSeq  int              `json:"next_seq"`

	cancel context.CancelFunc
}

// Notify delivers a message to connected browsers. It must not block.
type Notify func(typ string, payload any)

// Manager runs prompts and keeps transcripts.
type Manager struct {
	dir      string
	workDir  string
	mode     string
	registry *agents.Registry

	mu       sync.Mutex
	sessions map[string]*session
	running  int
	notify   Notify
	rootCtx  context.Context

	// Set only in "ask" mode.
	approvals *approvals.Server
	waiting   map[string]*question
}

// question is one action an agent is waiting for an answer on.
type question struct {
	req    protocol.PermissionRequest
	answer chan bool // buffered: the first answer wins
}

// NewManager loads saved sessions from dir. Agents run inside workDir with
// the given permission mode.
func NewManager(ctx context.Context, dir, workDir, mode string, registry *agents.Registry) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create session folder: %w", err)
	}
	m := &Manager{
		dir: dir, workDir: workDir, mode: mode, registry: registry,
		sessions: map[string]*session{}, notify: func(string, any) {}, rootCtx: ctx,
		waiting: map[string]*question{},
	}
	if mode == agents.ModeAsk {
		srv, err := approvals.Start(m.ask)
		if err != nil {
			return nil, err
		}
		m.approvals = srv
		go func() {
			<-ctx.Done()
			srv.Close()
		}()
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read session folder: %w", err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			slog.Warn("skipping unreadable session file", "file", e.Name(), "err", err)
			continue
		}
		var s session
		if err := json.Unmarshal(data, &s); err != nil || s.Meta.ID == "" {
			slog.Warn("skipping damaged session file", "file", e.Name())
			continue
		}
		if s.Meta.Status == protocol.StatusRunning {
			s.Meta.Status = protocol.StatusIdle // the daemon was stopped mid-turn
		}
		s.Meta.Waiting = 0
		m.sessions[s.Meta.ID] = &s
	}
	return m, nil
}

// SetNotify sets where live updates are sent.
func (m *Manager) SetNotify(n Notify) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.notify = n
}

// Running is how many sessions have an agent working right now.
func (m *Manager) Running() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *Manager) WorkDir() string { return m.workDir }
func (m *Manager) Mode() string    { return m.mode }

// List returns sessions, most recently active first.
func (m *Manager) List() []protocol.Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]protocol.Session, 0, len(m.sessions))
	for _, s := range m.sessions {
		out = append(out, s.Meta)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	return out
}

// History returns a session's transcript.
func (m *Manager) History(id string) (protocol.SessionHistoryResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return protocol.SessionHistoryResult{}, userErr("not_found", "That session no longer exists on this laptop.")
	}
	events := make([]protocol.Event, len(s.Events))
	copy(events, s.Events)
	res := protocol.SessionHistoryResult{Session: s.Meta, Events: events}
	for _, q := range m.waiting {
		if q.req.SessionID == id {
			res.Waiting = append(res.Waiting, q.req)
		}
	}
	sort.Slice(res.Waiting, func(i, j int) bool { return res.Waiting[i].ExpiresAt.Before(res.Waiting[j].ExpiresAt) })
	return res, nil
}

// ask puts an agent's permission question to the person and waits. No answer
// in time, a stopped turn, or anything unexpected all mean no.
func (m *Manager) ask(ctx context.Context, q approvals.Question) approvals.Answer {
	m.mu.Lock()
	s, ok := m.sessions[q.SessionID]
	if !ok || s.Meta.Status != protocol.StatusRunning {
		m.mu.Unlock()
		return approvals.Answer{Reason: "This session is not running, so nothing can be approved."}
	}
	if s.Meta.Waiting >= maxWaiting {
		m.mu.Unlock()
		return approvals.Answer{Reason: "Too many actions are already waiting for an answer. Ask for fewer at a time."}
	}
	summary, full := truncateRunes(q.Summary, 240), truncateRunes(q.Detail, maxDetail)
	if summary == "" {
		summary = agents.DescribeInput(q.Input)
	}
	if full == "" {
		full = detail(q.Input)
	}
	w := &question{
		req: protocol.PermissionRequest{
			ID: uuid.NewString(), SessionID: q.SessionID, Tool: truncateRunes(q.Tool, 80),
			Summary: summary, Detail: full,
			ExpiresAt: time.Now().Add(approvals.AnswerWithin).UTC(),
		},
		answer: make(chan bool, 1),
	}
	m.waiting[w.req.ID] = w
	s.Meta.Waiting++
	m.notify(protocol.TypePermissionRequest, w.req)
	m.notify(protocol.TypeSessionUpdated, s.Meta)
	m.mu.Unlock()

	timer := time.NewTimer(approvals.AnswerWithin)
	defer timer.Stop()
	outcome, reason := protocol.OutcomeExpired, "Nobody answered in time, so this was not allowed."
	select {
	case allow := <-w.answer:
		outcome, reason = protocol.OutcomeDenied, "The owner of this laptop said no to this. Do not try another way to do the same thing; ask what they would like instead."
		if allow {
			outcome = protocol.OutcomeAllowed
		}
	case <-timer.C:
	case <-ctx.Done(): // the agent stopped waiting
		reason = "The request was withdrawn."
	case <-m.rootCtx.Done():
		reason = "RCAgentX was switched off."
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.waiting, w.req.ID)
	s.Meta.Waiting = max(0, s.Meta.Waiting-1)
	what := w.req.Tool
	if w.req.Summary != "" {
		what += ": " + w.req.Summary
	}
	switch outcome {
	case protocol.OutcomeAllowed:
		m.appendLocked(s, protocol.KindApproval, "Allowed "+what, w.req.Tool)
	case protocol.OutcomeDenied:
		m.appendLocked(s, protocol.KindApproval, "Refused "+what, w.req.Tool)
	default:
		m.appendLocked(s, protocol.KindApproval, "Not answered, so not allowed. "+what, w.req.Tool)
	}
	m.notify(protocol.TypePermissionResolved, protocol.PermissionResolved{ID: w.req.ID, SessionID: q.SessionID, Outcome: outcome})
	m.notify(protocol.TypeSessionUpdated, s.Meta)
	m.saveLocked(s)
	return approvals.Answer{Allow: outcome == protocol.OutcomeAllowed, Reason: reason}
}

// Decide records the person's answer to a waiting question.
func (m *Manager) Decide(d protocol.PermissionDecision) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	w, ok := m.waiting[d.ID]
	if !ok || w.req.SessionID != d.SessionID {
		return userErr("not_found", "That request was already answered or ran out of time.")
	}
	select {
	case w.answer <- d.Allow:
	default: // someone else answered a moment ago
		return userErr("not_found", "That request was already answered.")
	}
	return nil
}

// detail is the full request as readable JSON, shortened if long.
func detail(input json.RawMessage) string {
	var buf bytes.Buffer
	if len(input) == 0 || json.Indent(&buf, input, "", "  ") != nil {
		return ""
	}
	return truncateRunes(buf.String(), maxDetail)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// Prompt sends text to a session, creating the session when req.SessionID is
// empty. It returns as soon as the agent has started.
func (m *Manager) Prompt(req protocol.SessionPrompt) (protocol.Session, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return protocol.Session{}, userErr("invalid_request", "Type a message first.")
	}
	if len(text) > maxPromptBytes {
		return protocol.Session{}, userErr("invalid_request", "That message is too long. Keep it under 32,000 characters.")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	var s *session
	if req.SessionID == "" {
		if len(m.sessions) >= maxSessions {
			return protocol.Session{}, userErr("limit", "This laptop has too many saved sessions. Delete old ones from the rcagentx sessions folder.")
		}
		s = &session{Meta: protocol.Session{
			ID: uuid.NewString(), Agent: req.Agent, Title: title(text), Status: protocol.StatusIdle,
		}}
	} else {
		var ok bool
		if s, ok = m.sessions[req.SessionID]; !ok {
			return protocol.Session{}, userErr("not_found", "That session no longer exists on this laptop.")
		}
	}

	adapter, ok := m.registry.Get(s.Meta.Agent)
	if !ok {
		return protocol.Session{}, userErr("invalid_request", "Choose which agent to use.")
	}
	if info := adapter.Info(m.rootCtx); !info.Available {
		return protocol.Session{}, userErr("agent_unavailable", "%s cannot be used on this laptop. %s", info.Label, info.Note)
	}
	if s.Meta.Status == protocol.StatusRunning {
		return protocol.Session{}, userErr("busy", "The agent is still working on the last message. Wait for it to finish or stop it.")
	}
	if m.running >= maxRunning {
		return protocol.Session{}, userErr("busy", "This laptop is already running %d sessions. Wait for one to finish.", maxRunning)
	}

	m.sessions[s.Meta.ID] = s
	ctx, cancel := context.WithCancel(m.rootCtx)
	s.cancel = cancel
	s.Meta.Status = protocol.StatusRunning
	m.running++
	m.appendLocked(s, protocol.KindUser, text, "")
	m.notify(protocol.TypeSessionUpdated, s.Meta)
	m.saveLocked(s)

	runReq := agents.RunRequest{Prompt: text, WorkDir: m.workDir, Mode: m.mode, ResumeID: s.ResumeID}
	release := func() {}
	if m.mode == agents.ModeAsk {
		// Agents that are not Claude Code ask through this, about this session.
		id := s.Meta.ID
		runReq.Ask = func(ctx context.Context, q approvals.Question) approvals.Answer {
			q.SessionID = id
			return m.ask(ctx, q)
		}
	}
	if m.approvals != nil {
		// If this fails Claude Code simply cannot ask, and stays read-only.
		if ep, done, err := m.approvals.Open(s.Meta.ID); err == nil {
			runReq.Approval, release = &agents.Approval{URL: ep.URL, Token: ep.Token}, done
		} else {
			slog.Error("approvals are unavailable for this turn", "err", err)
		}
	}
	go m.run(ctx, s, adapter, runReq, release)
	return s.Meta, nil
}

func (m *Manager) run(ctx context.Context, s *session, adapter agents.Adapter, req agents.RunRequest, release func()) {
	defer release() // the run's approvals key stops working
	var (
		resumeID string
		err      error
	)
	func() {
		// An adapter bug must not take the daemon down with it.
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("internal error while running the agent: %v", r)
			}
		}()
		resumeID, err = adapter.Run(ctx, req, func(kind, text, tool string) {
			m.mu.Lock()
			defer m.mu.Unlock()
			m.appendLocked(s, kind, text, tool)
		})
	}()

	m.mu.Lock()
	defer m.mu.Unlock()
	if resumeID != "" {
		s.ResumeID = resumeID
	}
	switch {
	case errors.Is(err, context.Canceled):
		s.Meta.Status = protocol.StatusIdle
		m.appendLocked(s, protocol.KindResult, "Stopped.", "")
	case err != nil:
		s.Meta.Status = protocol.StatusFailed
		m.appendLocked(s, protocol.KindError, err.Error(), "")
	default:
		s.Meta.Status = protocol.StatusIdle
		m.appendLocked(s, protocol.KindResult, "Finished.", "")
	}
	s.cancel()
	s.cancel = nil
	m.running--
	m.notify(protocol.TypeSessionUpdated, s.Meta)
	m.saveLocked(s)
}

// Stop cancels the running turn of a session.
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[id]
	if !ok {
		return userErr("not_found", "That session no longer exists on this laptop.")
	}
	if s.cancel != nil {
		s.cancel()
	}
	return nil
}

func (m *Manager) appendLocked(s *session, kind, text, tool string) {
	s.NextSeq++
	ev := protocol.Event{Seq: s.NextSeq, Time: time.Now().UTC(), Kind: kind, Text: text, Tool: tool}
	s.Events = append(s.Events, ev)
	if len(s.Events) > maxEvents {
		s.Events = s.Events[len(s.Events)-maxEvents:]
	}
	s.Meta.UpdatedAt = ev.Time
	m.notify(protocol.TypeSessionEvent, protocol.SessionEvent{SessionID: s.Meta.ID, Event: ev})
}

// saveLocked writes the session atomically. A failed save is logged, not
// fatal: the session keeps working from memory.
func (m *Manager) saveLocked(s *session) {
	data, err := json.Marshal(s)
	if err != nil {
		slog.Error("encode session", "session", s.Meta.ID, "err", err)
		return
	}
	path := filepath.Join(m.dir, s.Meta.ID+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		slog.Error("save session", "session", s.Meta.ID, "err", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		slog.Error("save session", "session", s.Meta.ID, "err", err)
	}
}

func title(text string) string {
	line := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	r := []rune(line)
	if len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return line
}
