// Package protocol defines the messages exchanged between the browser, the
// relay and the laptop daemon. Every message is one JSON envelope.
//
// The TypeScript mirror lives in apps/web/src/shared/protocol.ts. Change both
// together and bump Version on any breaking change.
package protocol

import (
	"encoding/json"
	"time"
)

const Version = 1

// MaxMessageBytes bounds a single WebSocket message in either direction.
const MaxMessageBytes = 256 * 1024

// Envelope is the frame for every message.
type Envelope struct {
	V        int             `json:"v"`
	Type     string          `json:"type"`
	ID       string          `json:"id,omitempty"`        // set by the sender of a request, echoed in the reply
	DeviceID string          `json:"device_id,omitempty"` // which laptop this is for, or from
	Payload  json.RawMessage `json:"payload,omitempty"`
}

// Message types.
const (
	// Browser -> relay.
	TypeAuth = "auth"

	// Relay -> browser.
	TypeAuthOK   = "auth.ok"
	TypePresence = "presence"

	// Relay -> daemon.
	TypeHello = "hello"

	// Browser -> daemon (forwarded by the relay).
	TypeAgentsList     = "agents.list"
	TypeSessionsList   = "sessions.list"
	TypeSessionHistory = "session.history"
	TypeSessionPrompt  = "session.prompt"
	TypeSessionStop    = "session.stop"

	// Daemon -> browser (forwarded by the relay).
	TypeAgentsListResult     = "agents.list.result"
	TypeSessionsListResult   = "sessions.list.result"
	TypeSessionHistoryResult = "session.history.result"
	TypeSessionUpdated       = "session.updated"
	TypeSessionEvent         = "session.event"

	// Either direction.
	TypeError = "error"
)

// BrowserToDevice lists the only types a browser may send to a daemon.
var BrowserToDevice = map[string]bool{
	TypeAgentsList:     true,
	TypeSessionsList:   true,
	TypeSessionHistory: true,
	TypeSessionPrompt:  true,
	TypeSessionStop:    true,
}

// DeviceToBrowser lists the only types a daemon may send to browsers.
var DeviceToBrowser = map[string]bool{
	TypeAgentsListResult:     true,
	TypeSessionsListResult:   true,
	TypeSessionHistoryResult: true,
	TypeSessionUpdated:       true,
	TypeSessionEvent:         true,
	TypeError:                true,
}

type AuthPayload struct {
	Token string `json:"token"`
}

type AuthOKPayload struct {
	Online []string `json:"online"` // ids of this user's devices that are connected now
}

type PresencePayload struct {
	Online bool `json:"online"`
}

type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Agent is a coding agent installed on the laptop.
type Agent struct {
	Name      string `json:"name"`  // "claude", "codex"
	Label     string `json:"label"` // "Claude Code"
	Version   string `json:"version,omitempty"`
	Available bool   `json:"available"`
	Note      string `json:"note,omitempty"`
}

type AgentsListResult struct {
	Agents         []Agent `json:"agents"`
	WorkDir        string  `json:"work_dir"`
	PermissionMode string  `json:"permission_mode"`
}

// Session statuses.
const (
	StatusIdle    = "idle"
	StatusRunning = "running"
	StatusFailed  = "failed"
)

// Session is one conversation with an agent on the laptop.
type Session struct {
	ID        string    `json:"id"`
	Agent     string    `json:"agent"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SessionsListResult struct {
	Sessions []Session `json:"sessions"`
}

// Event kinds.
const (
	KindUser      = "user"      // a prompt sent from the phone or browser
	KindAssistant = "assistant" // text from the agent
	KindTool      = "tool"      // the agent used a tool
	KindResult    = "result"    // the agent finished a turn
	KindError     = "error"
)

// Event is one entry in a session transcript.
type Event struct {
	Seq  int       `json:"seq"`
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	Text string    `json:"text,omitempty"`
	Tool string    `json:"tool,omitempty"`
}

type SessionRef struct {
	SessionID string `json:"session_id"`
}

type SessionHistoryResult struct {
	Session Session `json:"session"`
	Events  []Event `json:"events"`
}

type SessionPrompt struct {
	SessionID string `json:"session_id,omitempty"` // empty starts a new session
	Agent     string `json:"agent,omitempty"`      // required for a new session
	Text      string `json:"text"`
}

type SessionEvent struct {
	SessionID string `json:"session_id"`
	Event     Event  `json:"event"`
}

// New builds an envelope, marshalling payload.
func New(typ, id, deviceID string, payload any) (Envelope, error) {
	env := Envelope{V: Version, Type: typ, ID: id, DeviceID: deviceID}
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return Envelope{}, err
		}
		env.Payload = raw
	}
	return env, nil
}

// NewError builds an error envelope replying to request id.
func NewError(id, deviceID, code, message string) Envelope {
	env, _ := New(TypeError, id, deviceID, ErrorPayload{Code: code, Message: message})
	return env
}
