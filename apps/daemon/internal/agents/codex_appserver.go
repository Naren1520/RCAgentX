package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"rcagentx/apps/daemon/internal/approvals"
	"rcagentx/apps/daemon/internal/buildinfo"
	"rcagentx/packages/common/protocol"
)

// In "ask" mode Codex is driven through `codex app-server`, which, unlike
// `codex exec`, stops and asks before each action that needs permission.
// Codex runs read-only and every command or file change it wants beyond that
// is put to the person, one at a time. Nothing is ever approved "for the
// session".
//
// NOTE: written from the app-server documentation and tested only against a
// stand-in process, not yet run against a real Codex install. The shape of
// the approval reply ({"decision":"accept"|"decline"}) and the rule that a
// read-only sandbox with the "on-request" policy asks before every write or
// network use are read from the documentation, not observed.

const codexTooOld = "This version of Codex cannot ask before each action. Update Codex on this laptop, or choose another access setting in RCAgentX."

// codexRemembered bounds how many items of one turn are kept for approvals.
const codexRemembered = 256

type codexChange struct {
	Path string          `json:"path"`
	Kind json.RawMessage `json:"kind"` // "add", or {"type":"add"}
	Diff string          `json:"diff"`
}

type codexItem struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Command json.RawMessage `json:"command"` // a string, or a list of strings
	Cwd     string          `json:"cwd"`
	Status  string          `json:"status"`
	Changes []codexChange   `json:"changes"`
}

// codexShown is what the person is shown about one item.
type codexShown struct{ summary, detail string }

type codexTurn struct {
	conn *rpcConn
	req  RunRequest
	emit Emit
	// What Codex said it is about to do, by item id. A file-change approval
	// names only the item, so the changes shown come from here.
	changes  map[string]codexShown
	commands map[string]codexItem

	done    bool
	status  string
	failure string
}

func (c *Codex) runAppServer(ctx context.Context, req RunRequest, emit Emit) (string, error) {
	if req.ResumeID != "" && !codexThreadID.MatchString(req.ResumeID) {
		return "", errors.New("saved conversation id is not valid; start a new session")
	}
	conn, err := startRPC(ctx, "codex", []string{"app-server"}, c.launch, req.WorkDir, false)
	if err != nil {
		return "", err
	}
	defer conn.close()
	t := &codexTurn{conn: conn, req: req, emit: emit, changes: map[string]codexShown{}, commands: map[string]codexItem{}}

	fail := func(err error, sentence string) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var rpcErr *rpcError
		switch {
		case errors.Is(err, errAgentExited):
			return conn.withStderr(sentence)
		case errors.As(err, &rpcErr) && rpcErr.Code == -32601:
			return errors.New(codexTooOld)
		case errors.As(err, &rpcErr) && rpcErr.Message != "":
			return fmt.Errorf("%s Codex said: %s", sentence, truncate(rpcErr.Message, 300))
		}
		return errors.New(sentence)
	}

	if _, err := conn.setup(ctx, "initialize", map[string]any{"clientInfo": clientInfo()}, t.handle); err != nil {
		return "", fail(err, codexTooOld)
	}
	if err := conn.notify("initialized", nil); err != nil {
		return "", fail(err, "Codex stopped unexpectedly.")
	}

	var started struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	var raw json.RawMessage
	if req.ResumeID != "" {
		raw, err = conn.setup(ctx, "thread/resume", map[string]any{"threadId": req.ResumeID, "excludeTurns": true}, t.handle)
		if err != nil {
			return req.ResumeID, fail(err, "Codex could not reopen this conversation. Start a new session.")
		}
	} else {
		raw, err = conn.setup(ctx, "thread/start", map[string]any{
			"cwd": req.WorkDir, "approvalPolicy": "on-request", "sandbox": "read-only",
		}, t.handle)
		if err != nil {
			return "", fail(err, "Codex could not start a conversation.")
		}
	}
	if json.Unmarshal(raw, &started) != nil || started.Thread.ID == "" {
		return req.ResumeID, errors.New(codexTooOld)
	}
	threadID := started.Thread.ID
	// Only an id that can be used again is saved.
	resumeID := req.ResumeID
	if codexThreadID.MatchString(threadID) {
		resumeID = threadID
	}

	raw, err = conn.setup(ctx, "turn/start", map[string]any{
		"threadId":       threadID,
		"input":          []any{map[string]any{"type": "text", "text": req.Prompt}},
		"cwd":            req.WorkDir,
		"approvalPolicy": "on-request",
		"sandboxPolicy":  map[string]any{"type": "readOnly"},
	}, t.handle)
	if err != nil {
		return resumeID, fail(err, "Codex could not start working on this message.")
	}
	var turn struct {
		Turn struct {
			ID string `json:"id"`
		} `json:"turn"`
	}
	_ = json.Unmarshal(raw, &turn)

	for !t.done {
		msg, err := conn.recv(ctx)
		if ctx.Err() != nil {
			// Stop: ask Codex to interrupt, give it a moment, then it is killed.
			_, _ = conn.request("turn/interrupt", map[string]any{"threadId": threadID, "turnId": turn.Turn.ID})
			conn.drain(func(m rpcMessage) bool {
				t.handle(m)
				return t.done
			})
			return resumeID, ctx.Err()
		}
		if err != nil {
			if t.failure != "" {
				return resumeID, errors.New(truncate(t.failure, 600))
			}
			return resumeID, conn.withStderr("Codex stopped unexpectedly before finishing.")
		}
		t.handle(msg)
	}

	switch t.status {
	case "failed":
		if t.failure == "" {
			t.failure = "Codex stopped with an error."
		}
		return resumeID, errors.New(truncate(t.failure, 600))
	case "interrupted":
		return resumeID, errors.New("Codex stopped before finishing. Send the message again to retry.")
	}
	return resumeID, nil
}

func clientInfo() map[string]any {
	return map[string]any{"name": "rcagentx", "title": "RCAgentX", "version": buildinfo.Version}
}

// handle deals with one message from Codex. Every request is answered, and
// nothing is granted unless the person said yes to exactly that action.
func (t *codexTurn) handle(msg rpcMessage) {
	if msg.isRequest() {
		t.answer(msg)
		return
	}
	switch msg.Method {
	case "item/started":
		if item, ok := codexItemOf(msg.Params); ok {
			t.remember(item)
		}
	case "item/completed":
		item, ok := codexItemOf(msg.Params)
		if !ok {
			return
		}
		refused := item.Status == "declined"
		switch item.Type {
		case "agentMessage":
			if strings.TrimSpace(item.Text) != "" {
				t.emit(protocol.KindAssistant, truncate(item.Text, maxEventText), "")
			}
		case "commandExecution":
			if cmd := codexCommand(item.Command); cmd != "" && !refused {
				t.emit(protocol.KindTool, truncate(cmd, 240), "shell")
			}
		case "fileChange":
			if shown := codexChanges(item.Changes); shown.summary != "" && !refused && item.Status != "failed" {
				t.emit(protocol.KindTool, shown.summary, "edit")
			}
		}
	case "turn/completed":
		var p struct {
			Turn struct {
				Status string `json:"status"`
				Error  struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"turn"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		t.done, t.status = true, p.Turn.Status
		if p.Turn.Error.Message != "" {
			t.failure = p.Turn.Error.Message
		}
	case "error":
		var p struct {
			WillRetry bool   `json:"willRetry"`
			Message   string `json:"message"`
			Error     struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(msg.Params, &p) == nil && !p.WillRetry {
			if p.Error.Message != "" {
				t.failure = p.Error.Message
			} else if p.Message != "" {
				t.failure = p.Message
			}
		}
	}
}

func codexItemOf(params json.RawMessage) (codexItem, bool) {
	var p struct {
		Item codexItem `json:"item"`
	}
	if json.Unmarshal(params, &p) != nil || p.Item.Type == "" {
		return codexItem{}, false
	}
	return p.Item, true
}

func (t *codexTurn) remember(item codexItem) {
	if item.ID == "" || len(t.changes)+len(t.commands) >= codexRemembered {
		return
	}
	switch item.Type {
	case "fileChange":
		if shown := codexChanges(item.Changes); shown.summary != "" {
			t.changes[item.ID] = shown
		}
	case "commandExecution":
		item.Changes, item.Text = nil, ""
		if len(item.Command) <= 64*1024 {
			t.commands[item.ID] = item
		}
	}
}

func (t *codexTurn) answer(msg rpcMessage) {
	switch msg.Method {
	case "item/commandExecution/requestApproval":
		t.decide(msg, t.commandQuestion(msg.Params))
	case "item/fileChange/requestApproval":
		t.decide(msg, t.changeQuestion(msg.Params))
	case "mcpServer/elicitation/request":
		t.conn.reply(msg.ID, map[string]any{"action": "decline"})
	case "execCommandApproval", "applyPatchApproval": // how older versions asked
		t.conn.reply(msg.ID, map[string]any{"decision": "denied"})
	default:
		// Wider permissions, questions for the user, anything unknown.
		t.conn.refuseUnknown(msg.ID)
	}
}

// decide puts q to the person. A nil q means the request could not be shown
// honestly, and is refused without asking.
func (t *codexTurn) decide(msg rpcMessage, q *approvals.Question) {
	decision := "decline"
	if q != nil && t.req.Ask != nil && t.req.Ask(t.conn.alive, *q).Allow && t.conn.alive.Err() == nil {
		decision = "accept"
	}
	t.conn.reply(msg.ID, map[string]any{"decision": decision})
}

// codexAsk is the part of an approval request we understand. Anything else
// Codex attached is shown to the person as it came.
type codexAsk struct {
	ItemID    string
	Reason    string
	Command   string
	Cwd       string
	GrantRoot string
	Extra     string
}

func parseCodexAsk(params json.RawMessage) (codexAsk, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(params, &fields) != nil {
		return codexAsk{}, false
	}
	str := func(key string) string {
		var s string
		_ = json.Unmarshal(fields[key], &s)
		delete(fields, key)
		return s
	}
	a := codexAsk{ItemID: str("itemId"), Reason: str("reason"), Cwd: str("cwd"), GrantRoot: str("grantRoot")}
	a.Command = codexCommand(fields["command"])
	// Ids, a restatement of the command, and offers to stop asking, which
	// are never taken up.
	for _, key := range []string{"command", "threadId", "turnId", "approvalId", "commandActions",
		"availableDecisions", "proposedExecpolicyAmendment", "proposedNetworkPolicyAmendments"} {
		delete(fields, key)
	}
	keys := make([]string, 0, len(fields))
	for key, value := range fields {
		if s := strings.TrimSpace(string(value)); s != "null" && s != "" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var extra strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&extra, "%s: %s\n", key, truncate(string(fields[key]), 600))
	}
	a.Extra = strings.TrimSpace(extra.String())
	return a, true
}

func (t *codexTurn) commandQuestion(params json.RawMessage) *approvals.Question {
	a, ok := parseCodexAsk(params)
	if !ok {
		return nil
	}
	item := t.commands[a.ItemID]
	if a.Command == "" {
		a.Command = codexCommand(item.Command)
	}
	if a.Cwd == "" {
		a.Cwd = item.Cwd
	}
	if a.Command == "" {
		return nil // we cannot say what would run
	}
	if a.Cwd == "" {
		a.Cwd = "(Codex did not say)"
	}
	detail := "Command:\n" + a.Command + "\n\nFolder:\n" + a.Cwd
	if a.Reason != "" {
		detail += "\n\nWhy Codex asks:\n" + a.Reason
	}
	if a.Extra != "" {
		detail += "\n\nAlso part of this request:\n" + a.Extra
	}
	return &approvals.Question{Tool: "shell", Summary: truncate(a.Command, 240), Detail: truncate(detail, approvalDetailMax)}
}

func (t *codexTurn) changeQuestion(params json.RawMessage) *approvals.Question {
	a, ok := parseCodexAsk(params)
	if !ok {
		return nil
	}
	shown, known := t.changes[a.ItemID]
	// Without the changes there is nothing honest to show. A request to
	// write anywhere under a folder from now on is wider than one action.
	if !known || a.GrantRoot != "" {
		return nil
	}
	detail := shown.detail
	if a.Reason != "" {
		detail = "Why Codex asks:\n" + a.Reason + "\n\n" + detail
	}
	if a.Extra != "" {
		detail = "Also part of this request:\n" + a.Extra + "\n\n" + detail
	}
	return &approvals.Question{Tool: "edit", Summary: shown.summary, Detail: truncate(detail, approvalDetailMax)}
}

// codexCommand reads a command given as a string or as a list of arguments.
func codexCommand(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var parts []string
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	for i, p := range parts {
		if p == "" || strings.ContainsAny(p, " \t\r\n\"'") {
			parts[i] = strconv.Quote(p)
		}
	}
	return strings.Join(parts, " ")
}

// codexChanges describes a set of file changes: every path first, so none is
// lost when the diffs are long, then the diffs.
func codexChanges(changes []codexChange) codexShown {
	var paths []string
	var list, diffs strings.Builder
	for _, ch := range changes {
		if ch.Path == "" {
			return codexShown{} // a change to an unnamed file cannot be shown
		}
		paths = append(paths, ch.Path)
		fmt.Fprintf(&list, "  %s %s\n", codexChangeKind(ch.Kind), ch.Path)
		if diffs.Len() < 2*approvalDetailMax {
			fmt.Fprintf(&diffs, "\n%s\n%s\n", ch.Path, truncate(ch.Diff, approvalDetailMax))
		}
	}
	if len(paths) == 0 {
		return codexShown{}
	}
	summary := strings.Join(paths, ", ")
	if len(paths) > 1 {
		summary = fmt.Sprintf("%d files: %s", len(paths), summary)
	}
	return codexShown{
		summary: truncate(summary, 240),
		detail:  truncate("Files:\n"+list.String()+diffs.String(), approvalDetailMax),
	}
}

func codexChangeKind(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return truncate(s, 20)
	}
	var obj struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &obj) == nil && obj.Type != "" {
		return truncate(obj.Type, 20)
	}
	return "change"
}
