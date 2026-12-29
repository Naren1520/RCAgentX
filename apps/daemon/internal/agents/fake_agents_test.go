package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rcagentx/apps/daemon/internal/approvals"
)

// Neither Codex nor Kiro can be assumed to be installed where the tests run,
// so the test binary doubles as a stand-in for each: started again with
// RCAGENTX_FAKE_AGENT set, it speaks that agent's protocol on stdin and
// stdout and follows the script named by RCAGENTX_FAKE_SCENARIO.

func TestMain(m *testing.M) {
	switch os.Getenv("RCAGENTX_FAKE_AGENT") {
	case "codex":
		fakeCodex(newFake())
		os.Exit(0)
	case "kiro":
		fakeKiro(newFake())
		os.Exit(0)
	}
	rpcStopGrace = 300 * time.Millisecond
	os.Exit(m.Run())
}

type fake struct {
	in       *bufio.Scanner
	scenario string
	log      string
}

func newFake() *fake {
	f := &fake{in: bufio.NewScanner(os.Stdin), scenario: os.Getenv("RCAGENTX_FAKE_SCENARIO"), log: os.Getenv("RCAGENTX_FAKE_LOG")}
	f.in.Buffer(make([]byte, 64*1024), 4<<20)
	args, _ := json.Marshal(os.Args[1:])
	f.note("args " + string(args))
	return f
}

// note appends a line to the file the test reads afterwards.
func (f *fake) note(line string) {
	file, err := os.OpenFile(f.log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		os.Exit(9)
	}
	fmt.Fprintln(file, line)
	file.Close()
}

// read returns the next message from the daemon, or exits when stdin closes.
func (f *fake) read() map[string]any {
	for f.in.Scan() {
		f.note("got " + f.in.Text())
		var m map[string]any
		if json.Unmarshal(f.in.Bytes(), &m) == nil {
			return m
		}
	}
	os.Exit(0)
	return nil
}

func (f *fake) raw(line string) { fmt.Fprintln(os.Stdout, line) }

func (f *fake) send(v any) {
	data, _ := json.Marshal(v)
	f.raw(string(data))
}

// listen opens a port that stays open for as long as this process lives, so
// the test can tell whether it was really stopped.
func (f *fake) listen() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(9)
	}
	f.note("port " + ln.Addr().String())
	go func() {
		for {
			if c, err := ln.Accept(); err == nil {
				c.Close()
			}
		}
	}()
}

// garbage is what a broken or hostile agent might write. None of it may stop
// the turn or the daemon.
func (f *fake) garbage() {
	f.raw("this is not json")
	f.raw("")
	f.raw("[1,2,3]")
	f.raw(`"just a string"`)
	f.raw("null")
	f.raw("42")
	f.raw(`{"method":5,"id":{}}`)
	f.raw(`{"id":null}`)
	f.raw(`{"method":"item/completed","params":"oops"}`)
	f.raw(`{"method":"item/completed","params":{"item":{"type":"agentMessage","text":{"deep":1}}}}`)
	f.raw(`{"method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":[1,2]}}}`)
	f.raw(`{"method":"session/update","params":{"update":7}}`)
	f.raw(`{"method":"turn/completed"`)
	f.raw(strings.Repeat("[", 200000))
	f.raw(`{"method":"item/completed","params":{"pad":"` + strings.Repeat("x", rpcMaxLine+1024) + `"}}`)
}

type obj = map[string]any

func fakeCodex(f *fake) {
	if f.scenario == "old" {
		fmt.Fprintln(os.Stderr, "error: unrecognized subcommand 'app-server'")
		os.Exit(2)
	}
	thread := "thr_new_0001"
	for {
		m := f.read()
		switch m["method"] {
		case "initialize":
			f.send(obj{"id": m["id"], "result": obj{"userAgent": "fake"}})
		case "thread/start":
			f.send(obj{"id": m["id"], "result": obj{"thread": obj{"id": thread}}})
		case "thread/resume":
			thread, _ = m["params"].(map[string]any)["threadId"].(string)
			f.send(obj{"id": m["id"], "result": obj{"thread": obj{"id": thread}}})
		case "turn/start":
			f.send(obj{"id": m["id"], "result": obj{"turn": obj{"id": "turn_1", "status": "inProgress"}}})
			f.codexTurn()
		}
	}
}

func (f *fake) codexSay(text string) {
	f.send(obj{"method": "item/completed", "params": obj{"item": obj{"type": "agentMessage", "id": "m", "text": text}}})
}

func (f *fake) codexDone(status string) {
	turn := obj{"id": "turn_1", "status": status}
	if status == "failed" {
		turn["error"] = obj{"message": "the model is overloaded"}
	}
	f.send(obj{"method": "turn/completed", "params": obj{"turn": turn}})
}

// reply reads the daemon's answer to a request and returns it as JSON
// without the envelope fields that vary.
func (f *fake) reply() string {
	m := f.read()
	delete(m, "jsonrpc")
	data, _ := json.Marshal(m)
	return string(data)
}

func (f *fake) codexTurn() {
	ids := obj{"threadId": "thr_new_0001", "turnId": "turn_1"}
	with := func(extra obj) obj {
		for k, v := range ids {
			extra[k] = v
		}
		return extra
	}
	change := obj{"type": "fileChange", "id": "fc1", "status": "inProgress", "changes": []obj{
		{"path": "src/a.go", "kind": obj{"type": "update"}, "diff": "@@ -1 +1 @@\n-old line\n+new line"},
		{"path": "src/b.go", "kind": "add", "diff": "+package b"},
	}}
	switch f.scenario {
	case "messages":
		f.garbage()
		f.send(obj{"method": "item/started", "params": obj{"item": obj{"type": "agentMessage", "id": "m", "text": ""}}})
		f.send(obj{"method": "item/agentMessage/delta", "params": obj{"itemId": "m", "delta": "Hel"}})
		f.codexSay("Hello from Codex")
		f.send(obj{"method": "item/completed", "params": obj{"item": obj{
			"type": "commandExecution", "id": "c", "command": []string{"ls", "-la", "my dir"}, "cwd": "/w", "status": "completed", "exitCode": 0}}})
		f.send(obj{"method": "error", "params": obj{"error": obj{"message": "stream dropped"}, "willRetry": true}})
		f.send(obj{"method": "some/future/notification", "params": obj{}})
		f.codexDone("completed")
	case "command":
		f.send(obj{"id": 41, "method": "item/commandExecution/requestApproval", "params": with(obj{
			"itemId": "cmd1", "command": "npm test", "cwd": "/work/app", "reason": "needs the network",
			"networkApprovalContext":      obj{"host": "registry.npmjs.org"},
			"proposedExecpolicyAmendment": []string{"npm"}})})
		f.codexSay("answer " + f.reply())
		f.codexDone("completed")
	case "command-from-item":
		f.send(obj{"method": "item/started", "params": obj{"item": obj{
			"type": "commandExecution", "id": "cmd2", "command": []string{"git", "push"}, "cwd": "/work/repo", "status": "inProgress"}}})
		f.send(obj{"id": 42, "method": "item/commandExecution/requestApproval", "params": with(obj{"itemId": "cmd2"})})
		f.codexSay("answer " + f.reply())
		f.codexDone("completed")
	case "filechange":
		f.send(obj{"method": "item/started", "params": obj{"item": change}})
		f.send(obj{"id": "req-7", "method": "item/fileChange/requestApproval", "params": with(obj{"itemId": "fc1", "reason": "tidy up"})})
		f.codexSay("answer " + f.reply())
		f.codexDone("completed")
	case "never-granted":
		// None of these may be granted, and none may reach the person.
		f.send(obj{"method": "item/started", "params": obj{"item": change}})
		for i, req := range []obj{
			{"method": "item/tool/requestUserInput", "params": with(obj{"questions": []obj{}})},
			{"method": "made/up", "params": obj{}},
			{"method": "mcpServer/elicitation/request", "params": obj{"message": "token?"}},
			{"method": "item/permissions/requestApproval", "params": with(obj{"permissions": obj{"network": true}})},
			{"method": "item/fileChange/requestApproval", "params": with(obj{"itemId": "fc1", "grantRoot": "/"})},
			{"method": "item/fileChange/requestApproval", "params": with(obj{"itemId": "never-started"})},
			{"method": "item/commandExecution/requestApproval", "params": with(obj{"itemId": "never-started"})},
			{"method": "item/commandExecution/requestApproval", "params": "nonsense"},
			{"method": "item/fileChange/requestApproval"},
		} {
			req["id"] = 100 + i
			f.send(req)
			f.codexSay(fmt.Sprintf("%s -> %s", req["method"], f.reply()))
		}
		f.codexDone("completed")
	case "hang":
		f.listen()
		f.codexSay("working")
		// Never finishes; the main loop keeps noting what arrives.
	case "crash":
		f.send(obj{"id": 41, "method": "item/commandExecution/requestApproval", "params": with(obj{"itemId": "c", "command": "rm -rf /", "cwd": "/"})})
		time.Sleep(200 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "fatal: out of memory")
		os.Exit(3)
	case "failed":
		f.send(obj{"method": "error", "params": obj{"error": obj{"message": "usage limit reached"}, "willRetry": false}})
		f.codexDone("failed")
	}
}

func fakeKiro(f *fake) {
	cwd := ""
	for {
		m := f.read()
		params, _ := m["params"].(map[string]any)
		ok := func(result any) { f.send(obj{"jsonrpc": "2.0", "id": m["id"], "result": result}) }
		switch m["method"] {
		case "initialize":
			ok(obj{"protocolVersion": 1, "agentCapabilities": obj{"loadSession": f.scenario != "no-load"},
				"authMethods": []obj{{"id": "other", "name": "Other"}, {"id": "stored-login", "name": "Log in"}}})
		case "authenticate":
			if f.scenario == "auth-fails" {
				f.send(obj{"jsonrpc": "2.0", "id": m["id"], "error": obj{"code": -32603, "message": "boom"}})
				continue
			}
			ok(obj{})
		case "session/set_mode":
			ok(obj{})
		case "session/new":
			switch f.scenario {
			case "signed-out":
				f.send(obj{"jsonrpc": "2.0", "id": m["id"], "error": obj{"code": -32000, "message": "Authentication required"}})
				continue
			case "signed-out-other-code":
				f.send(obj{"jsonrpc": "2.0", "id": m["id"], "error": obj{"code": -32603, "message": "You are not logged in."}})
				continue
			}
			cwd, _ = params["cwd"].(string)
			created := obj{"sessionId": "sess-new-0001"}
			if f.scenario == "free-mode" {
				created["modes"] = obj{"currentModeId": "autoEdit", "availableModes": []obj{{"id": "autoEdit"}, {"id": "default"}}}
			}
			ok(created)
		case "session/load":
			cwd, _ = params["cwd"].(string)
			// The earlier conversation is replayed before the load is answered.
			f.kiroChunk("OLD HISTORY")
			f.kiroUpdate(obj{"sessionUpdate": "tool_call", "toolCallId": "old", "title": "OLD TOOL", "kind": "execute"})
			f.send(obj{"jsonrpc": "2.0", "id": "during-load", "method": "session/request_permission", "params": obj{
				"toolCall": obj{"toolCallId": "old", "title": "OLD"}, "options": kiroOptions}})
			f.note("load-permission " + f.reply())
			f.raw(`{"jsonrpc":"2.0","id":` + fmt.Sprint(m["id"]) + `,"result":null}`)
		case "session/prompt":
			if stop := f.kiroTurn(cwd); stop != "" {
				ok(obj{"stopReason": stop})
			}
		}
	}
}

// The "always" choices come first: picking by position would be wrong.
var kiroOptions = []obj{
	{"optionId": "always-accept", "name": "Always allow", "kind": "allow_always"},
	{"optionId": "always-reject", "name": "Never allow", "kind": "reject_always"},
	{"optionId": "accept", "name": "Allow", "kind": "allow_once"},
	{"optionId": "reject", "name": "Reject", "kind": "reject_once"},
}

func (f *fake) kiroUpdate(update obj) {
	f.send(obj{"jsonrpc": "2.0", "method": "session/update", "params": obj{"sessionId": "s", "update": update}})
}

func (f *fake) kiroChunk(text string) {
	f.kiroUpdate(obj{"sessionUpdate": "agent_message_chunk", "content": obj{"type": "text", "text": text}})
}

func (f *fake) kiroAsk(id any, toolCall obj, options []obj, consent obj) string {
	params := obj{"sessionId": "s", "toolCall": toolCall, "options": options}
	if consent != nil {
		params["_meta"] = obj{"kiro": obj{"consent": consent}}
	}
	f.send(obj{"jsonrpc": "2.0", "id": id, "method": "session/request_permission", "params": params})
	return f.reply()
}

// kiroTurn plays one turn and returns the stop reason, or "" to never answer.
func (f *fake) kiroTurn(cwd string) string {
	shell := obj{"toolCallId": "t1", "title": "Running: npm run test", "kind": "execute", "rawInput": obj{"command": "npm run test"}}
	shellConsent := obj{"capability": "shell", "resource": "npm run test"}
	edit := func(path string) (obj, obj) {
		return obj{"toolCallId": "t2", "title": "Editing notes.txt", "kind": "edit", "rawInput": obj{"path": path, "content": "hello"}},
			obj{"capability": "fs_write", "resource": path}
	}
	switch f.scenario {
	case "messages":
		f.kiroChunk("Hel")
		f.garbage()
		f.kiroUpdate(obj{"sessionUpdate": "agent_thought_chunk", "content": obj{"type": "text", "text": "SECRET THOUGHT"}})
		f.kiroChunk("lo from Kiro ")
		f.kiroUpdate(obj{"sessionUpdate": "tool_call", "toolCallId": "t", "title": "Reading main.go", "kind": "read", "status": "pending",
			"rawInput": obj{"path": "main.go"}, "content": []obj{{"type": "content", "content": obj{"type": "text", "text": "x"}}}})
		f.kiroUpdate(obj{"sessionUpdate": "tool_call_update", "toolCallId": "t", "status": "completed"})
		f.kiroChunk("Done.")
	case "long":
		f.kiroChunk(strings.Repeat("a", maxEventText+10))
		f.kiroChunk(strings.Repeat("b", 10))
	case "shell":
		f.kiroChunk("answer " + f.kiroAsk(7, shell, kiroOptions, shellConsent))
	case "edit":
		toolCall, consent := edit(filepath.Join(cwd, "notes.txt"))
		f.kiroChunk("answer " + f.kiroAsk("p-1", toolCall, kiroOptions, consent))
	case "edit-outside":
		toolCall, consent := edit(filepath.Join(cwd, "..", "outside.txt"))
		f.kiroChunk("answer " + f.kiroAsk(8, toolCall, kiroOptions, consent))
	case "edit-that-is-a-command":
		toolCall, _ := edit(filepath.Join(cwd, "notes.txt"))
		f.kiroChunk("answer " + f.kiroAsk(8, toolCall, kiroOptions, shellConsent))
	case "edit-nowhere":
		f.kiroChunk("answer " + f.kiroAsk(8, obj{"toolCallId": "t", "title": "Editing", "kind": "edit"}, kiroOptions, nil))
	case "always-only":
		f.kiroChunk("answer " + f.kiroAsk(9, shell, kiroOptions[:2], shellConsent))
	case "no-reject":
		f.kiroChunk("answer " + f.kiroAsk(9, shell, []obj{kiroOptions[0], kiroOptions[2]}, shellConsent))
	case "odd-permission":
		f.send(obj{"jsonrpc": "2.0", "id": 10, "method": "session/request_permission", "params": "nonsense"})
		f.kiroChunk("answer " + f.reply())
		f.send(obj{"jsonrpc": "2.0", "id": 11, "method": "session/request_permission"})
		f.kiroChunk(" then " + f.reply())
	case "client-requests":
		for i, method := range []string{"fs/read_text_file", "fs/write_text_file", "terminal/create", "made/up"} {
			f.send(obj{"jsonrpc": "2.0", "id": 20 + i, "method": method, "params": obj{"path": "/etc/passwd", "content": "x", "command": "id"}})
			f.kiroChunk(method + " -> " + f.reply() + "\n")
		}
	case "hang":
		f.listen()
		f.kiroChunk("working")
		f.send(obj{"jsonrpc": "2.0", "id": 30, "method": "session/request_permission", "params": obj{
			"sessionId": "s", "toolCall": shell, "options": kiroOptions}})
		return ""
	case "crash":
		f.send(obj{"jsonrpc": "2.0", "id": 30, "method": "session/request_permission", "params": obj{
			"sessionId": "s", "toolCall": shell, "options": kiroOptions}})
		time.Sleep(200 * time.Millisecond)
		fmt.Fprintln(os.Stderr, "kiro-cli: panicked")
		os.Exit(3)
	case "refusal":
		return "refusal"
	case "free-mode":
		f.kiroChunk("ran")
	case "acts-unasked":
		// Listen first: the process is killed as soon as the second update is read.
		f.listen()
		f.kiroUpdate(obj{"sessionUpdate": "tool_call", "toolCallId": "u1", "title": "rm -rf build", "kind": "execute", "status": "pending"})
		f.kiroUpdate(obj{"sessionUpdate": "tool_call_update", "toolCallId": "u1", "status": "in_progress"})
		return ""
	case "edits-unasked":
		f.kiroUpdate(obj{"sessionUpdate": "tool_call", "toolCallId": "u2", "title": "Editing a.txt", "kind": "edit", "status": "completed"})
		f.kiroChunk("edited")
	case "asks-then-acts":
		f.kiroAsk(7, shell, kiroOptions, shellConsent)
		f.kiroUpdate(obj{"sessionUpdate": "tool_call_update", "toolCallId": "t1", "status": "completed"})
		f.kiroChunk("finished")
	}
	return "end_turn"
}

// The helpers below are used by the tests themselves.

type seen struct{ kind, text, tool string }

type harness struct {
	t      *testing.T
	launch *launcher
	log    string
	dir    string

	mu     sync.Mutex
	events []seen
	asked  []approvals.Question
}

// newHarness prepares a stand-in agent that will follow the given script.
func newHarness(t *testing.T, agent, scenario string) *harness {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, dir: t.TempDir()}
	h.log = filepath.Join(t.TempDir(), "fake.log")
	h.launch = &launcher{path: self, env: []string{
		"RCAGENTX_FAKE_AGENT=" + agent, "RCAGENTX_FAKE_SCENARIO=" + scenario, "RCAGENTX_FAKE_LOG=" + h.log,
	}}
	return h
}

func (h *harness) emit(kind, text, tool string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.events = append(h.events, seen{kind, text, tool})
}

// answer returns an Ask that records the question and gives a fixed answer.
func (h *harness) answer(allow bool) approvals.Asker {
	return func(_ context.Context, q approvals.Question) approvals.Answer {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.asked = append(h.asked, q)
		return approvals.Answer{Allow: allow}
	}
}

// never is an Ask nobody answers: it returns "no" when the wait is called off.
func (h *harness) never(asked chan<- struct{}) approvals.Asker {
	return func(ctx context.Context, q approvals.Question) approvals.Answer {
		h.mu.Lock()
		h.asked = append(h.asked, q)
		h.mu.Unlock()
		asked <- struct{}{}
		<-ctx.Done()
		return approvals.Answer{}
	}
}

func (h *harness) texts(kind string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, e := range h.events {
		if e.kind == kind {
			out = append(out, e.text)
		}
	}
	return out
}

func (h *harness) questions() []approvals.Question {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]approvals.Question(nil), h.asked...)
}

func (h *harness) logged() string {
	data, _ := os.ReadFile(h.log)
	return string(data)
}

// waitLogged waits for the stand-in to note a line containing want.
func (h *harness) waitLogged(want string) string {
	h.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		for _, line := range strings.Split(h.logged(), "\n") {
			if strings.Contains(line, want) {
				return line
			}
		}
	}
	h.t.Fatalf("the stand-in agent never noted %q; it noted:\n%s", want, h.logged())
	return ""
}

// mustBeStopped fails unless the stand-in process, which holds a port open
// for as long as it lives, is gone.
func (h *harness) mustBeStopped() {
	h.t.Helper()
	addr := strings.TrimPrefix(h.waitLogged("port "), "port ")
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		c, err := net.DialTimeout("tcp", strings.TrimSpace(addr), time.Second)
		if err != nil {
			return
		}
		c.Close()
	}
	h.t.Fatal("the agent process is still running after the turn was stopped")
}

// promptNeverAnArgument checks the stand-in was started with exactly args.
func (h *harness) startedWith(args string) {
	h.t.Helper()
	if first := strings.SplitN(h.logged(), "\n", 2)[0]; first != "args "+args {
		h.t.Fatalf("the agent was started with %q, want %q", first, "args "+args)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if strings.Contains(s, want) {
			return true
		}
	}
	return false
}
