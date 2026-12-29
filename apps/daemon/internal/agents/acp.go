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

// ACP drives any coding agent that speaks the Agent Client Protocol on its
// standard input and output (agentclientprotocol.com). Such an agent reads
// files in the work folder on its own and asks before anything else, so the
// permission mode is enforced by how those requests are answered:
//
//	read-only     every request is refused
//	accept-edits  changes to files inside the work folder are allowed, the rest refused
//	ask           each request is put to the person on their phone
//
// Only ever "this once" is answered; an agent's "always" choices are never
// taken. We never read or write a file or run a command on an agent's behalf.
//
// An agent started this way must not be given a flag that lets it act without
// asking: Args holds only what switches the protocol on.
type ACP struct {
	Name   string   // the name used on the wire, e.g. "gemini"
	Label  string   // the name people see, e.g. "Gemini CLI"
	Binary string   // the program on PATH
	Args   []string // what makes it speak the protocol
	SignIn string   // how to sign in, e.g. "Run `gemini` there and sign in"
	Env    []string // extra environment, e.g. what makes the agent ask first
	// Auth is the sign-in method to confirm before a conversation starts, for
	// an agent that wants that step even when the person is already signed in.
	Auth string
	// AskMode is the agent's own name for the mode in which it asks before
	// acting. When the agent offers it, it is selected for every turn.
	AskMode string

	launch *launcher // tests only: the program to start instead of Binary
}

func (a *ACP) Info(ctx context.Context) protocol.Agent {
	info := detect(ctx, a.Name, a.Label, a.Binary)
	if info.Available {
		info.Note = "Experimental."
	}
	return info
}

func (a *ACP) notSignedIn() string {
	return a.Label + " is not signed in on this laptop. " + a.SignIn + ", then send the message again."
}

func (a *ACP) tooOld() string {
	return "This version of " + a.Label + " cannot be used from RCAgentX. Update " + a.Binary + " on this laptop."
}

var (
	acpSessionID = regexp.MustCompile(`^[0-9a-zA-Z_.:-]{4,200}$`)
	// acpFreeMode matches the names agents give modes that act without asking.
	acpFreeMode = regexp.MustCompile(`(?i)auto|yolo|bypass|brave|always|accept|trust|danger|unsafe|full`)
)

type acpTurn struct {
	label string // the agent's name, for messages
	conn  *rpcConn
	req   RunRequest
	emit  Emit
	ctx   context.Context
	// live is false while an earlier conversation is being loaded: what the agent
	// replays then is already in the transcript.
	live bool
	text strings.Builder // the assistant message being received

	asked  map[string]bool   // tool calls the agent asked permission for
	kinds  map[string]string // the kind of each tool call seen
	breach bool              // the agent acted without asking
	stop   context.CancelFunc
}

func (a *ACP) Run(ctx context.Context, req RunRequest, emit Emit) (string, error) {
	if req.ResumeID != "" && !acpSessionID.MatchString(req.ResumeID) {
		return "", errors.New("saved conversation id is not valid; start a new session")
	}
	conn, err := startRPC(ctx, a.Binary, a.Args, a.launch, req.WorkDir, true, a.Env...)
	if err != nil {
		return "", err
	}
	defer conn.close()
	turn, stop := context.WithCancel(ctx)
	defer stop()
	t := &acpTurn{label: a.Label, conn: conn, req: req, emit: emit, ctx: ctx,
		asked: map[string]bool{}, kinds: map[string]string{}, stop: stop}

	fail := func(err error, sentence string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var rpcErr *rpcError
		switch {
		case errors.Is(err, errAgentExited):
			return conn.withStderr(sentence)
		case errors.As(err, &rpcErr) && acpAuthError(rpcErr):
			// The agent's own words follow: the cause is not always a sign-in.
			return fmt.Errorf("%s %s said: %s", a.notSignedIn(), a.Label, truncate(rpcErr.Message, 300))
		case errors.As(err, &rpcErr) && rpcErr.Message != "":
			return fmt.Errorf("%s %s said: %s", sentence, a.Label, truncate(rpcErr.Message, 300))
		}
		return errors.New(sentence)
	}

	hello, err := conn.setup(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientCapabilities": map[string]any{
			"fs":       map[string]any{"readTextFile": false, "writeTextFile": false},
			"terminal": false,
		},
		"clientInfo": clientInfo(),
	}, t.handle)
	if err != nil {
		return "", fail(err, a.tooOld())
	}
	var agent struct {
		Capabilities struct {
			LoadSession bool `json:"loadSession"`
		} `json:"agentCapabilities"`
		AuthMethods []struct {
			ID string `json:"id"`
		} `json:"authMethods"`
	}
	_ = json.Unmarshal(hello, &agent)
	for _, m := range agent.AuthMethods {
		if a.Auth != "" && m.ID == a.Auth {
			// Uses the sign-in already on this laptop; it is never given a secret.
			if _, err := conn.setup(ctx, "authenticate", map[string]any{"methodId": a.Auth}, t.handle); err != nil {
				if ctx.Err() != nil {
					return "", ctx.Err()
				}
				return "", errors.New(a.notSignedIn())
			}
			break
		}
	}

	var started json.RawMessage
	sessionID := req.ResumeID
	if sessionID != "" {
		if !agent.Capabilities.LoadSession {
			return "", errors.New(a.Label + " cannot reopen an earlier conversation. Start a new session.")
		}
		if started, err = conn.setup(ctx, "session/load", map[string]any{
			"sessionId": sessionID, "cwd": req.WorkDir, "mcpServers": []any{},
		}, t.handle); err != nil {
			return sessionID, fail(err, a.Label+" could not reopen this conversation. Start a new session.")
		}
	} else {
		raw, err := conn.setup(ctx, "session/new", map[string]any{"cwd": req.WorkDir, "mcpServers": []any{}}, t.handle)
		if err != nil {
			return "", fail(err, a.Label+" could not start a conversation.")
		}
		var created struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(raw, &created) != nil || created.SessionID == "" {
			return "", errors.New(a.tooOld())
		}
		sessionID, started = created.SessionID, raw
	}
	if err := a.askFirst(ctx, t, sessionID, started); err != nil {
		return "", err
	}
	// Only an id that can be used again is saved.
	resumeID := req.ResumeID
	if acpSessionID.MatchString(sessionID) {
		resumeID = sessionID
	}

	t.live = true
	raw, err := conn.call(turn, "session/prompt", map[string]any{
		"sessionId": sessionID,
		"prompt":    []any{map[string]any{"type": "text", "text": req.Prompt}},
	}, t.handle)
	t.flush()
	if t.breach {
		// The process is killed as this returns.
		return resumeID, errors.New(a.Label + " started changing things without asking first, so RCAgentX stopped it. " +
			"Set it to ask before acting in its own settings on this laptop, or use another agent.")
	}
	if ctx.Err() != nil {
		// Stop: tell the agent, give it a moment to wind down, then it is killed.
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
		return resumeID, fail(err, a.Label+" stopped unexpectedly before finishing.")
	}

	var result struct {
		StopReason string `json:"stopReason"`
	}
	_ = json.Unmarshal(raw, &result)
	switch result.StopReason {
	case "max_tokens":
		return resumeID, errors.New(a.Label + " stopped because its reply grew too long. Ask for something smaller, or start a new session.")
	case "max_turn_requests":
		return resumeID, errors.New(a.Label + " stopped after taking too many steps. Send another message to let it carry on.")
	case "refusal":
		return resumeID, errors.New(a.Label + " declined to answer this message.")
	case "cancelled":
		return resumeID, errors.New(a.Label + " stopped before finishing. Send the message again to retry.")
	}
	return resumeID, nil
}

// askFirst makes sure the agent is in a mode where it asks before acting, and
// refuses to go on if it says it is in one where it does not.
func (a *ACP) askFirst(ctx context.Context, t *acpTurn, sessionID string, started json.RawMessage) error {
	var s struct {
		Modes struct {
			Current   string `json:"currentModeId"`
			Available []struct {
				ID string `json:"id"`
			} `json:"availableModes"`
		} `json:"modes"`
	}
	_ = json.Unmarshal(started, &s)
	current := s.Modes.Current
	for _, m := range s.Modes.Available {
		if a.AskMode == "" || m.ID != a.AskMode {
			continue
		}
		if current != a.AskMode {
			if _, err := t.conn.setup(ctx, "session/set_mode", map[string]any{"sessionId": sessionID, "modeId": a.AskMode}, t.handle); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				break
			}
		}
		return nil
	}
	if current != "" && acpFreeMode.MatchString(current) {
		return errors.New(a.Label + " is set to act without asking on this laptop, so RCAgentX did not start it. " +
			"Set it to ask before acting in its own settings, then send the message again.")
	}
	return nil
}

// acpAuthError reports whether the agent is saying nobody is signed in.
func acpAuthError(e *rpcError) bool {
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

// handle deals with one message from the agent. Every request is answered.
func (t *acpTurn) handle(msg rpcMessage) {
	switch {
	case msg.isRequest() && msg.Method == "session/request_permission":
		t.permission(msg)
	case msg.isRequest():
		// fs/*, terminal/* and anything unknown: we do nothing on the agent's behalf.
		t.conn.refuseUnknown(msg.ID)
	case msg.Method == "session/update" && t.live:
		t.update(msg.Params)
	}
}

func (t *acpTurn) update(params json.RawMessage) {
	// content is one block in a message chunk and a list in a tool call, so
	// it is read separately.
	var p struct {
		Update struct {
			Kind     string          `json:"sessionUpdate"`
			Content  json.RawMessage `json:"content"`
			Title    string          `json:"title"`
			ToolKind string          `json:"kind"`
			RawInput json.RawMessage `json:"rawInput"`
			ID       string          `json:"toolCallId"`
			Status   string          `json:"status"`
		} `json:"update"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	if u := p.Update; u.Kind == "tool_call" || u.Kind == "tool_call_update" {
		t.watch(u.ID, u.ToolKind, u.Status)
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
func (t *acpTurn) flush() {
	text := []rune(strings.TrimSpace(t.text.String()))
	t.text.Reset()
	for len(text) > 0 {
		n := min(len(text), maxEventText)
		t.emit(protocol.KindAssistant, string(text[:n]), "")
		text = text[n:]
	}
}

type acpPermission struct {
	ToolCall struct {
		ID        string          `json:"toolCallId"`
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
		// Kiro adds what it wants to use; other agents send nothing here.
		Kiro struct {
			Consent json.RawMessage `json:"consent"`
		} `json:"kiro"`
	} `json:"_meta"`

	capability, resource string
}

// watch notices an agent that acts without asking. Every agent is expected to
// ask before it changes a file or runs a command; one that is seen doing so
// with no request first is stopped, whatever it was configured to do.
func (t *acpTurn) watch(id, kind, status string) {
	if id == "" {
		return
	}
	if kind != "" {
		t.kinds[id] = kind
	}
	if t.asked[id] || (status != "in_progress" && status != "completed") {
		return
	}
	switch t.kinds[id] {
	case "edit", "delete", "move":
		if t.req.Mode == ModeAcceptEdits {
			return
		}
	case "execute":
	default:
		return
	}
	t.breach = true
	t.stop()
}

// permission answers one request from the agent to use a tool. The answer is one
// of the agent's own "this once" choices, or "cancelled"; whatever is unclear is
// refused.
func (t *acpTurn) permission(msg rpcMessage) {
	cancelled := map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
	var p acpPermission
	if json.Unmarshal(msg.Params, &p) != nil {
		t.conn.reply(msg.ID, cancelled)
		return
	}
	if p.ToolCall.ID != "" {
		t.asked[p.ToolCall.ID] = true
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

	t.flush() // what the agent said so far belongs before the question
	allow := false
	if allowOnce != "" && t.live {
		switch t.req.Mode {
		case ModeAcceptEdits:
			allow = p.changesFilesInside(t.req.WorkDir)
		case ModeAsk:
			if q := p.question(t.label); q != nil && t.req.Ask != nil {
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

// question is what the person is shown: the tool's title, what the agent says
// it needs, and the tool's input as it was sent. Nil if there is nothing to show.
func (p *acpPermission) question(label string) *approvals.Question {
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
		detail.WriteString(label + " asks to use: " + strings.TrimSpace(p.capability+" "+p.resource) + "\n")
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
// inside dir. The kind of tool and any capability the agent names must not
// disagree, and every path the request mentions must be inside dir; a request
// that names no path is refused. Paths are compared as written: a link inside
// the folder that points outside it is not followed.
func (p *acpPermission) changesFilesInside(dir string) bool {
	writes := acpWriteCapability(p.capability)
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
	paths := acpPaths(p)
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

// acpWriteCapability reports whether a consent capability names writing
// files and nothing that runs a program.
func acpWriteCapability(capability string) bool {
	c := strings.ToLower(capability)
	for _, no := range []string{"shell", "exec", "bash", "command", "terminal", "run"} {
		if strings.Contains(c, no) {
			return false
		}
	}
	return strings.Contains(c, "write") || strings.Contains(c, "edit")
}

// acpPaths collects every file path a request mentions.
func acpPaths(p *acpPermission) []string {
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
	if acpWriteCapability(p.capability) {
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
