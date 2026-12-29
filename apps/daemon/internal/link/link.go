// Package link keeps the daemon connected to the relay and answers requests
// that arrive over that connection.
package link

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"rcagentx/apps/daemon/internal/agents"
	"rcagentx/apps/daemon/internal/sessions"
	"rcagentx/packages/common/protocol"
)

// ErrUnpaired means the relay rejected the device token: the laptop was
// removed from the account. Retrying cannot fix that.
var ErrUnpaired = errors.New("this laptop was removed from your account; sign in again to reconnect it")

const (
	minBackoff = time.Second
	maxBackoff = time.Minute
	outBuffer  = 512
)

type Link struct {
	relayURL string
	token    string
	registry *agents.Registry
	sessions *sessions.Manager

	// OnStatus, if set before Run, is told each time the connection comes up
	// (connected, nil) or goes down (not connected, why).
	OnStatus func(connected bool, err error)

	mu  sync.Mutex
	out chan []byte // nil while disconnected
}

func New(relayURL, token string, registry *agents.Registry, mgr *sessions.Manager) *Link {
	l := &Link{relayURL: strings.TrimRight(relayURL, "/"), token: token, registry: registry, sessions: mgr}
	mgr.SetNotify(func(typ string, payload any) { l.push(typ, "", payload) })
	return l
}

// Run stays connected until ctx is cancelled, reconnecting with exponential
// backoff and jitter so a relay restart does not get hit by every laptop at
// the same instant.
func (l *Link) Run(ctx context.Context) error {
	backoff := minBackoff
	for {
		started := time.Now()
		err := l.connect(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, ErrUnpaired) {
			return err
		}
		if l.OnStatus != nil {
			l.OnStatus(false, err)
		}
		if time.Since(started) > 30*time.Second {
			backoff = minBackoff // it was a healthy connection; start over
		}
		wait := backoff/2 + rand.N(backoff/2+1)
		slog.Warn("disconnected from relay, retrying", "in", wait.Round(time.Millisecond).String(), "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (l *Link) connect(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	ws, resp, err := websocket.Dial(dialCtx, l.relayURL+"/ws/device", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + l.token}},
	})
	cancel()
	if err != nil {
		if resp != nil && resp.StatusCode == http.StatusUnauthorized {
			return ErrUnpaired
		}
		return fmt.Errorf("connect to relay: %w", err)
	}
	defer ws.CloseNow()
	ws.SetReadLimit(protocol.MaxMessageBytes)
	slog.Info("connected to relay")
	if l.OnStatus != nil {
		l.OnStatus(true, nil)
	}

	ctx, stop := context.WithCancel(ctx)
	defer stop()

	out := make(chan []byte, outBuffer)
	l.mu.Lock()
	l.out = out
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.out = nil
		l.mu.Unlock()
	}()

	go func() { // single writer
		defer stop()
		for {
			select {
			case <-ctx.Done():
				return
			case msg := <-out:
				wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				err := ws.Write(wctx, websocket.MessageText, msg)
				cancel()
				if err != nil {
					return
				}
			}
		}
	}()

	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == 4003 {
				return ErrUnpaired
			}
			return err
		}
		var env protocol.Envelope
		if json.Unmarshal(data, &env) != nil || env.V != protocol.Version {
			continue
		}
		l.handle(ctx, env)
	}
}

// push queues a message for the relay. While disconnected, or if the queue
// is full, the message is dropped: browsers re-read history on reconnect.
func (l *Link) push(typ, id string, payload any) {
	env, err := protocol.New(typ, id, "", payload)
	if err != nil {
		slog.Error("encode message", "type", typ, "err", err)
		return
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return
	}
	if len(raw) > protocol.MaxMessageBytes {
		slog.Warn("dropping oversized message", "type", typ, "bytes", len(raw))
		return
	}
	l.mu.Lock()
	out := l.out
	l.mu.Unlock()
	if out == nil {
		return
	}
	select {
	case out <- raw:
	default:
		slog.Warn("outgoing queue full, dropping message", "type", typ)
	}
}

func (l *Link) fail(id string, err error) {
	var ue *sessions.Error
	if errors.As(err, &ue) {
		l.push(protocol.TypeError, id, protocol.ErrorPayload{Code: ue.Code, Message: ue.Message})
		return
	}
	slog.Error("request failed", "err", err)
	l.push(protocol.TypeError, id, protocol.ErrorPayload{Code: "internal", Message: "The laptop could not handle that request."})
}

func (l *Link) handle(ctx context.Context, env protocol.Envelope) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("panic handling message", "type", env.Type, "panic", fmt.Sprint(r))
			l.push(protocol.TypeError, env.ID, protocol.ErrorPayload{Code: "internal", Message: "The laptop could not handle that request."})
		}
	}()

	badPayload := &sessions.Error{Code: "invalid_request", Message: "The request was not understood."}

	switch env.Type {
	case protocol.TypeHello:
		// Nothing to do; the relay confirmed who we are.

	case protocol.TypeAgentsList:
		// Detection shells out to each CLI, so keep it off the read loop.
		go l.push(protocol.TypeAgentsListResult, env.ID, protocol.AgentsListResult{
			Agents:         l.registry.List(ctx),
			WorkDir:        l.sessions.WorkDir(),
			PermissionMode: l.sessions.Mode(),
		})

	case protocol.TypeSessionsList:
		l.push(protocol.TypeSessionsListResult, env.ID, protocol.SessionsListResult{Sessions: l.sessions.List()})

	case protocol.TypeSessionHistory:
		var ref protocol.SessionRef
		if json.Unmarshal(env.Payload, &ref) != nil {
			l.fail(env.ID, badPayload)
			return
		}
		res, err := l.sessions.History(ref.SessionID)
		if err != nil {
			l.fail(env.ID, err)
			return
		}
		// Send only as much recent history as fits in one message.
		for len(res.Events) > 0 {
			env, _ := protocol.New(protocol.TypeSessionHistoryResult, "", "", res)
			if raw, _ := json.Marshal(env); len(raw) <= protocol.MaxMessageBytes-1024 {
				break
			}
			res.Events = res.Events[(len(res.Events)+1)/2:]
		}
		l.push(protocol.TypeSessionHistoryResult, env.ID, res)

	case protocol.TypeSessionPrompt:
		var p protocol.SessionPrompt
		if json.Unmarshal(env.Payload, &p) != nil {
			l.fail(env.ID, badPayload)
			return
		}
		meta, err := l.sessions.Prompt(p)
		if err != nil {
			l.fail(env.ID, err)
			return
		}
		l.push(protocol.TypeSessionUpdated, env.ID, meta)

	case protocol.TypeSessionStop:
		var ref protocol.SessionRef
		if json.Unmarshal(env.Payload, &ref) != nil {
			l.fail(env.ID, badPayload)
			return
		}
		if err := l.sessions.Stop(ref.SessionID); err != nil {
			l.fail(env.ID, err)
		}

	case protocol.TypePermissionDecision:
		var d protocol.PermissionDecision
		if json.Unmarshal(env.Payload, &d) != nil || d.ID == "" {
			l.fail(env.ID, badPayload)
			return
		}
		if err := l.sessions.Decide(d); err != nil {
			l.fail(env.ID, err)
			return
		}
		// Tell the sender it arrived; everyone hears the outcome separately.
		outcome := protocol.OutcomeDenied
		if d.Allow {
			outcome = protocol.OutcomeAllowed
		}
		l.push(protocol.TypePermissionResolved, env.ID, protocol.PermissionResolved{ID: d.ID, SessionID: d.SessionID, Outcome: outcome})
	}
}
