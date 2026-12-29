// Package approvals lets an agent running on this laptop ask the person, on
// their phone, before it does something that needs permission.
//
// Claude Code can hand its permission questions to a tool on an MCP server.
// This package is that server. Agents driven over their own protocol (Codex,
// Kiro) use the same Question, Answer and Asker types directly. It listens on this machine only, each agent
// run gets its own random key that stops working when the run ends, and a
// question is answered "no" unless the person says yes in time.
package approvals

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// ServerName and ToolName are how the agent refers to the question tool.
	ServerName = "rcagentx"
	ToolName   = "approve"

	maxBody = 1 << 20

	// AnswerWithin is how long the person has to answer. Claude Code gives up
	// on a silent tool call after five minutes, so this stays under that.
	AnswerWithin = 4 * time.Minute
	// Grace is the extra time the agent waits for our reply to arrive.
	Grace = 30 * time.Second
)

// Question is one thing an agent wants to do.
type Question struct {
	SessionID string
	Tool      string
	Input     json.RawMessage
	// Summary and Detail are what the person is shown. Agents whose requests
	// are not a single JSON input (a diff, a command and its folder) fill
	// these in; when empty they are worked out from Input.
	Summary string
	Detail  string
}

// Answer is the person's reply.
type Answer struct {
	Allow  bool
	Reason string // shown to the agent when the answer is no
}

// Asker gets a question in front of the person and waits for the answer. It
// must return when ctx ends.
type Asker func(ctx context.Context, q Question) Answer

// Endpoint is what one agent run needs to reach the server.
type Endpoint struct {
	URL   string
	Token string
}

// Server answers permission questions from agent runs on this laptop.
type Server struct {
	ask Asker
	ln  net.Listener
	srv *http.Server

	mu   sync.Mutex
	runs map[string]string // key -> session id
}

// Start listens on a free port of the loopback address. Nothing outside this
// machine can connect to it.
func Start(ask Asker) (*Server, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("open the approvals port: %w", err)
	}
	s := &Server{ask: ask, ln: ln, runs: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", s.handle)
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("approvals server stopped", "err", err)
		}
	}()
	return s, nil
}

// Close stops the server. Questions still waiting are answered "no".
func (s *Server) Close() {
	_ = s.srv.Close()
}

// Open gives one agent run a key. Call the returned function when the run
// ends; the key stops working at once.
func (s *Server) Open(sessionID string) (Endpoint, func(), error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return Endpoint{}, nil, fmt.Errorf("make an approvals key: %w", err)
	}
	key := hex.EncodeToString(raw)
	s.mu.Lock()
	s.runs[key] = sessionID
	s.mu.Unlock()
	closeRun := func() {
		s.mu.Lock()
		delete(s.runs, key)
		s.mu.Unlock()
	}
	return Endpoint{URL: "http://" + s.ln.Addr().String() + "/mcp", Token: key}, closeRun, nil
}

func (s *Server) sessionFor(r *http.Request) (string, bool) {
	given, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || given == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, session := range s.runs {
		if subtle.ConstantTimeCompare([]byte(key), []byte(given)) == 1 {
			return session, true
		}
	}
	return "", false
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	// A web page open in a browser on this laptop must not be able to talk to
	// this port. Browsers always send Origin on such requests; agents do not.
	if r.Header.Get("Origin") != "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	sessionID, ok := s.sessionFor(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodPost {
		// This server never starts a conversation, so there is no stream to open.
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	var req rpcRequest
	if json.Unmarshal(body, &req) != nil || req.Method == "" {
		writeRPC(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "Parse error"}})
		return
	}
	if len(req.ID) == 0 {
		// A notification: nothing to answer.
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		resp.Result = map[string]any{
			"protocolVersion": cmpOr(p.ProtocolVersion, "2025-06-18"),
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": ServerName, "version": "1"},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": []any{map[string]any{
			"name":        ToolName,
			"description": "Asks the owner of this laptop whether a tool may be used.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tool_name":   map[string]any{"type": "string"},
					"input":       map[string]any{"type": "object"},
					"tool_use_id": map[string]any{"type": "string"},
				},
				"required": []string{"tool_name", "input"},
			},
		}}}
	case "tools/call":
		resp.Result = s.call(r.Context(), sessionID, req.Params)
	default:
		resp.Error = &rpcError{Code: -32601, Message: "Method not found"}
	}
	writeRPC(w, resp)
}

// call handles one permission question. Whatever goes wrong, the answer is no.
func (s *Server) call(ctx context.Context, sessionID string, params json.RawMessage) any {
	var p struct {
		Name      string `json:"name"`
		Arguments struct {
			ToolName string          `json:"tool_name"`
			Input    json.RawMessage `json:"input"`
		} `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil || p.Name != ToolName || p.Arguments.ToolName == "" {
		return decision(Answer{Reason: "The permission request was not understood, so it was refused."}, nil)
	}
	answer := s.ask(ctx, Question{SessionID: sessionID, Tool: p.Arguments.ToolName, Input: p.Arguments.Input})
	return decision(answer, p.Arguments.Input)
}

// decision is the reply in the form Claude Code expects from a permission
// prompt tool: one text block holding JSON.
func decision(a Answer, input json.RawMessage) any {
	var body any
	if a.Allow {
		if len(input) == 0 {
			input = json.RawMessage("{}")
		}
		body = map[string]any{"behavior": "allow", "updatedInput": input}
	} else {
		body = map[string]any{"behavior": "deny", "message": cmpOr(a.Reason, "The owner of this laptop did not allow this.")}
	}
	text, _ := json.Marshal(body)
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": string(text)}}}
}

func writeRPC(w http.ResponseWriter, resp rpcResponse) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
