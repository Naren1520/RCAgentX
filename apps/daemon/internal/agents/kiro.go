package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"rcagentx/apps/daemon/internal/approvals"
	"rcagentx/packages/common/protocol"
)

// Kiro drives the Kiro command-line tool through `kiro-cli acp`, which speaks
// the Agent Client Protocol. Kiro reads files in the work folder on its own
// and asks us before anything else, so the permission mode is enforced by how
// those requests are answered:
//
//	read-only     every request is refused
//	accept-edits  changes to files inside the work folder are allowed, the rest refused
//	ask           each request is put to the person on their phone
//
// Only ever "this once" is answered; Kiro's "always" choices are never taken.
// We never read or write a file or run a command on Kiro's behalf.
//
// NOTE: written from the Kiro and Agent Client Protocol documentation and
// tested only against a stand-in process, not yet run against a real Kiro
// install. In particular the names Kiro gives a file-write capability, the
// fields of a tool's input that hold its paths, and the error it reports when
// not signed in are read from the documentation or guessed, and are handled
// so that a wrong guess refuses rather than allows.
type Kiro struct {
	launch *launcher // tests only: the program to start instead of kiro-cli
}

// `kiro` on PATH is the Kiro editor; only `kiro-cli` is the agent.
const kiroBinary = "kiro-cli"

func (k *Kiro) Info(ctx context.Context) protocol.Agent {
	a := detect(ctx, "kiro", "Kiro", kiroBinary)
	if a.Available {
		a.Note = "Experimental."
	}
	return a
}

var kiroSessionID = regexp.MustCompile(`^[0-9a-zA-Z_-]{8,128}$`)

const (
	kiroNotSignedIn = "Kiro is not signed in on this laptop. Run `kiro-cli login` there, then send the message again."
	kiroTooOld      = "This version of Kiro's command-line tool cannot be used from RCAgentX. Update kiro-cli on this laptop."
)

type kiroTurn struct {
	conn *rpcConn
	req  RunRequest
	emit Emit
	ctx  context.Context
	// live is false while an earlier conversation is being loaded: what Kiro
	// replays then is already in the transcript.
	live bool
	text strings.Builder // the assistant message being received
}

func (k *Kiro) Run(ctx context.Context, req RunRequest, emit Emit) (string, error) {
	if req.ResumeID != "" && !kiroSessionID.MatchString(req.ResumeID) {
		return "", errors.New("saved conversation id is not valid; start a new session")
	}
	// No --trust-tools, --agent or --model: they switch Kiro to an older engine.
	conn, err := startRPC(ctx, kiroBinary, []string{"acp"}, k.launch, req.WorkDir, true)
	if err != nil {
		return "", err
	}
	defer conn.close()
	t := &kiroTurn{conn: conn, req: req, emit: emit, ctx: ctx}

	fail := func(err error, sentence string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var rpcErr *rpcError
		switch {
		case errors.Is(err, errAgentExited):
			return conn.withStderr(sentence)
		case errors.As(err, &rpcErr) && kiroAuthError(rpcErr):
			return errors.New(kiroNotSignedIn)
		case errors.As(err, &rpcErr) && rpcErr.Message != "":
			return fmt.Errorf("%s Kiro said: %s", sentence, truncate(rpcErr.Message, 300))
		}
		return errors.New(sentence)
	}

	if _, err := conn.setup(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": clientInfo(),
	}, t.handle); err != nil {
		return "", fail(err, kiroTooOld)
	}

	sessionID := req.ResumeID
	if sessionID != "" {
		if _, err := conn.setup(ctx, "session/load", map[string]any{
			"sessionId": sessionID, "cwd": req.WorkDir, "mcpServers": []any{},
		}, t.handle); err != nil {
			return sessionID, fail(err, "Kiro could not reopen this conversation. Start a new session.")
		}
	} else {
		raw, err := conn.setup(ctx, "session/new", map[string]any{"cwd": req.WorkDir, "mcpServers": []any{}}, t.handle)
		if err != nil {
			return "", fail(err, "Kiro could not start a conversation.")
		}
		var created struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(raw, &created) != nil || created.SessionID == "" {
			return "", errors.New(kiroTooOld)
		}
		sessionID = created.SessionID
	}
	// Only an id that can be used again is saved.
	resumeID := req.ResumeID
	if kiroSessionID.MatchString(sessionID) {
		resumeID = sessionID
	}

	t.live = true
	raw, err := conn.call(ctx, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": req.Prompt}},
	}, t.handle)
	t.flush()
	if ctx.Err() != nil {
		// Stop: tell Kiro, give it a moment to wind down, then it is killed.
		_ = conn.notify("session/cancel", map[string]any{"sessionId": sessionID})
		conn.drain(func(m rpcMessage) bool {
			if m.isRequest() {
				t.handle(m) // answered "cancelled"
			}
			return m.isResponse()
		})
		return resumeID, ctx.Err()
	}
	if err != nil {
		return resumeID, fail(err, "Kiro stopped unexpectedly before finishing.")
	}

	var result struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(raw, &result)
	switch result.StopReason {
	case "max_tokens":
		return resumeID, errors.New("Kiro stopped because its reply grew too long. Ask for something smaller, or start a new session.")
	case "max_turn_requests":
		return resumeID, errors.New("Kiro stopped after taking too many steps. Send another message to let it carry on.")
	case "refusal":
		return resumeID, errors.New("Kiro declined to answer this message.")
	case "cancelled":
		return resumeID, errors.New("Kiro stopped before finishing. Send the message again to retry.")
	}
	return resumeID, nil
}

// kiroAuthError reports whether Kiro is saying nobody is signed in.
func kiroAuthError(e *rpcError) bool {
	if e.Code == -32000 { // the protocol's "authentication required"
		return true
	}
	msg := strings.ToLower(e.Message)
	for _, hint := range []string{"authenticat", "not logged in", "log in", "login", "sign in", "signed in", "unauthorized"} {
		if strings.Contains(msg, hint) {
			return true
		}
	}
	return false
}

// handle deals with one message from Kiro. Every request is answered.
func (t *kiroTurn) handle(msg rpcMessage) {
	switch {
	case msg.isRequest() && msg.Method == "session/request_permission":
		t.permission(msg)
	case msg.isRequest():
		// fs/*, terminal/* and anything unknown: we do nothing on Kiro's behalf.
		t.conn.refuseUnknown(msg.ID)
	case msg.Method == "session/update" && t.live:
		t.update(msg.Params)
	}
}

func (t *kiroTurn) update(params json.RawMessage) {
	// content is one block in a message chunk and a list in a tool call, so
	// it is read separately.
	var p struct {
		Update struct {
			Kind     string          `json:"sessionUpdate"`
			Content  json.RawMessage `json:"content"`
			Title    string          `json:"title"`
			ToolKind string          `json:"kind"`
			RawInput json.RawMessage `json:"rawInput"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	switch u := p.Update; u.Kind {
	case "agent_message_chunk":
		var block struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		// Chunks are fragments of one message: join them.
		if json.Unmarshal(u.Content, &block) == nil && (block.Type == "text" || block.Type == "") {
			t.text.WriteString(block.Text)
			if t.text.Len() >= maxEventText {
				t.flush()
			}
		}
	case "tool_call":
		t.flush()
		what := describeInput(u.RawInput)
		if what == "" {
			what = truncate(u.Title, 240)
		}
		t.emit(protocol.KindTool, what, truncate(cmpOr(u.ToolKind, "tool"), 80))
	}
}

// flush emits the assistant text received so far as whole messages.
func (t *kiroTurn) flush() {
	text := []rune(strings.TrimSpace(t.text.String()))
	t.text.Reset()
	for len(text) > 0 {
		n := min(len(text), maxEventText)
		t.emit(protocol.KindAssistant, string(text[:n]), "")
		text = text[n:]
	}
}

type kiroPermission struct {
	ToolCall struct {
		Title     string          `json:"title"`
		Kind      string          `json:"kind"`
		RawInput  json.RawMessage `json:"rawInput"`
		Locations json.RawMessage `json:"locations"`
	} `json:"toolCall"`
	Options []struct {
		OptionID string `json:"optionId"`
		Kind     string `json:"kind"`
	} `json:"options"`
	Meta struct {
		Kiro struct {
			Consent json.RawMessage `json:"consent"`
		} `json:"kiro"`
	} `json:"_meta"`

	capability, resource string
}

// permission answers one request from Kiro to use a tool. The answer is one
// of Kiro's own "this once" choices, or "cancelled"; whatever is unclear is
// refused.
func (t *kiroTurn) permission(msg rpcMessage) {
	cancelled := map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
	var p kiroPermission
	if json.Unmarshal(msg.Params, &p) != nil {
		t.conn.reply(msg.ID, cancelled)
		return
	}
	var consent map[string]any
	_ = json.Unmarshal(p.Meta.Kiro.Consent, &consent)
	p.capability, _ = consent["capability"].(string)
	p.resource, _ = consent["resource"].(string)

	var allowOnce, rejectOnce string
	for _, o := range p.Options {
		switch {
		case o.OptionID == "":
		case o.Kind == "allow_once" && allowOnce == "":
			allowOnce = o.OptionID
		case o.Kind == "reject_once" && rejectOnce == "":
			rejectOnce = o.OptionID
		}
	}
	selected := func(id string) any {
		if id == "" {
			return cancelled
		}
		return map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": id}}
	}

	t.flush() // what Kiro said so far belongs before the question
	allow := false
	if allowOnce != "" && t.live {
		switch t.req.Mode {
		case ModeAcceptEdits:
			allow = p.changesFilesInside(t.req.WorkDir)
		case ModeAsk:
			if q := p.question(); q != nil && t.req.Ask != nil {
				allow = t.req.Ask(t.conn.alive, *q).Allow
			}
		}
	}
	switch {
	case t.ctx.Err() != nil || t.conn.alive.Err() != nil:
		t.conn.reply(msg.ID, cancelled) // the turn was stopped while this waited
	case allow:
		t.conn.reply(msg.ID, selected(allowOnce))
	default:
		t.conn.reply(msg.ID, selected(rejectOnce))
	}
}

// question is what the person is shown: the tool's title, what Kiro says it
// needs, and the tool's input as Kiro sent it. Nil if there is nothing to show.
func (p *kiroPermission) question() *approvals.Question {
	input := indentJSON(p.ToolCall.RawInput)
	summary := describeInput(p.ToolCall.RawInput)
	if summary == "" {
		summary = cmpOr(p.resource, p.ToolCall.Title)
	}
	if summary == "" {
		return nil
	}
	var detail strings.Builder
	if p.ToolCall.Title != "" {
		detail.WriteString(p.ToolCall.Title + "\n\n")
	}
	if p.ToolCall.Kind != "" {
		detail.WriteString("Kind of action: " + p.ToolCall.Kind + "\n")
	}
	if p.capability != "" || p.resource != "" {
		detail.WriteString("Kiro asks to use: " + strings.TrimSpace(p.capability+" "+p.resource) + "\n")
	}
	if input != "" {
		detail.WriteString("\nInput:\n" + input)
	}
	return &approvals.Question{
		Tool:    truncate(cmpOr(p.ToolCall.Kind, cmpOr(p.capability, "tool")), 80),
		Summary: truncate(summary, 240),
		Detail:  truncate(strings.TrimSpace(detail.String()), approvalDetailMax),
	}
}

// changesFilesInside reports whether the request is only a change to files
// inside dir. The kind of tool and the capability Kiro names must not
// disagree, and every path the request mentions must be inside dir; a request
// that names no path is refused. Paths are compared as written: a link inside
// the folder that points outside it is not followed.
func (p *kiroPermission) changesFilesInside(dir string) bool {
	writes := kiroWriteCapability(p.capability)
	switch p.ToolCall.Kind {
	case "edit", "delete", "move":
		if p.capability != "" && !writes {
			return false
		}
	case "":
		if !writes {
			return false
		}
	default:
		return false
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	paths := kiroPaths(p)
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		rel, err := filepath.Rel(dir, filepath.Clean(path))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return false
		}
	}
	return len(paths) > 0
}

// kiroWriteCapability reports whether a consent capability names writing
// files and nothing that runs a program.
func kiroWriteCapability(capability string) bool {
	c := strings.ToLower(capability)
	for _, no := range []string{"shell", "exec", "bash", "command", "terminal", "run"} {
		if strings.Contains(c, no) {
			return false
		}
	}
	return strings.Contains(c, "write") || strings.Contains(c, "edit")
}

// kiroPaths collects every file path a request mentions.
func kiroPaths(p *kiroPermission) []string {
	var paths []string
	add := func(v any) {
		switch v := v.(type) {
		case string:
			if v != "" {
				paths = append(paths, v)
			}
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok && s != "" {
					paths = append(paths, s)
				}
			}
		}
	}
	var locations []map[string]any
	_ = json.Unmarshal(p.ToolCall.Locations, &locations)
	for _, l := range locations {
		add(l["path"])
	}
	var input map[string]any
	_ = json.Unmarshal(p.ToolCall.RawInput, &input)
	for _, key := range []string{"path", "paths", "file_path", "filePath", "file", "filename",
		"source", "destination", "old_path", "new_path", "oldPath", "newPath", "from", "to"} {
		add(input[key])
	}
	if kiroWriteCapability(p.capability) {
		add(p.resource)
	}
	return paths
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
