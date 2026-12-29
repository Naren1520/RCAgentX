package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

// Some agents are driven as a long-lived child process that exchanges
// JSON-RPC messages, one per line, over its stdin and stdout. rpcConn is that
// conversation. Everything the child sends is treated as untrusted: lines
// that are too long or are not a JSON-RPC message are skipped, and nothing it
// sends can make the daemon do more than answer it.

const (
	// rpcMaxLine bounds one message from the child. Longer lines are skipped.
	rpcMaxLine = 8 << 20
	// rpcStartWithin is how long the child has to answer each setup step.
	rpcStartWithin = 60 * time.Second
)

// rpcStopGrace is how long a child gets to react to "stop" before it is
// killed. A variable so tests can shorten it.
var rpcStopGrace = time.Second

// errAgentExited means the child closed its output or could not be written to.
var errAgentExited = errors.New("the agent process stopped")

// launcher replaces the program an adapter starts. Only tests set one.
type launcher struct {
	path string
	args []string // placed before the adapter's own arguments
	env  []string
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

// rpcMessage is anything the child can send: a request (method and id), a
// notification (method only) or a response (id only).
type rpcMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

func (m rpcMessage) hasID() bool {
	id := bytes.TrimSpace(m.ID)
	return len(id) > 0 && !bytes.Equal(id, []byte("null"))
}

func (m rpcMessage) isRequest() bool  { return m.Method != "" && m.hasID() }
func (m rpcMessage) isResponse() bool { return m.Method == "" && m.hasID() }

type rpcOut struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  any             `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcConn struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stderr  *tailBuffer
	version bool // write "jsonrpc":"2.0" on every message
	kill    context.CancelFunc
	// alive ends when the turn is stopped or the child's output ends, so a
	// question put to the person is withdrawn if the agent is gone.
	alive context.Context
	in    chan rpcMessage // closed when the child's output ends
	done  chan struct{}   // closed when the reader has finished

	unwatch   func() bool
	closeOnce sync.Once
	wmu       sync.Mutex
	nextID    int64
}

// startRPC starts binary in dir. ctx is the turn: once it ends the child is
// killed shortly afterwards whatever else happens. The caller must call close.
func startRPC(ctx context.Context, binary string, args []string, l *launcher, dir string, version bool, extraEnv ...string) (*rpcConn, error) {
	var (
		path string
		env  []string
		err  error
	)
	if l != nil {
		path, env = l.path, append([]string{}, l.env...)
		args = append(append([]string{}, l.args...), args...)
	} else if path, err = exec.LookPath(binary); err != nil {
		return nil, fmt.Errorf("%s is not installed on this laptop", binary)
	}

	procCtx, kill := context.WithCancel(context.Background())
	cmd := exec.CommandContext(procCtx, path, args...)
	noWindow(cmd)
	cmd.Dir = dir
	if env = append(env, extraEnv...); len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	stderr := &tailBuffer{n: 4096}
	cmd.Stderr = stderr
	killTree(cmd) // stopping must also stop whatever the agent spawned
	cmd.WaitDelay = 5 * time.Second

	stdin, err := cmd.StdinPipe()
	if err != nil {
		kill()
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		kill()
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}
	if err := cmd.Start(); err != nil {
		kill()
		return nil, fmt.Errorf("start %s: %w", binary, err)
	}

	alive, gone := context.WithCancel(ctx)
	c := &rpcConn{
		cmd: cmd, stdin: stdin, stderr: stderr, version: version, kill: kill, alive: alive,
		in: make(chan rpcMessage, 64), done: make(chan struct{}),
	}
	// Even if the adapter is stuck, a stopped turn ends the child.
	c.unwatch = context.AfterFunc(ctx, func() {
		select {
		case <-time.After(rpcStopGrace + 2*time.Second):
			kill()
		case <-procCtx.Done():
		}
	})
	go func() {
		defer close(c.done)
		defer close(c.in)
		defer gone()
		reader := bufio.NewReaderSize(stdout, 64*1024)
		for {
			line, ok, readErr := readLine(reader, rpcMaxLine)
			var msg rpcMessage
			if ok && len(line) > 0 && json.Unmarshal(line, &msg) == nil && (msg.Method != "" || msg.hasID()) {
				select {
				case c.in <- msg:
				case <-procCtx.Done():
					return
				}
			}
			if readErr != nil {
				return
			}
		}
	}()
	return c, nil
}

// readLine reads one line of at most max bytes. A longer line is read to its
// end and reported as not ok, without being kept in memory.
func readLine(r *bufio.Reader, max int) (line []byte, ok bool, err error) {
	ok = true
	for {
		chunk, readErr := r.ReadSlice('\n')
		if ok {
			if len(line)+len(chunk) > max {
				ok, line = false, nil
			} else {
				line = append(line, chunk...)
			}
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		return bytes.TrimSpace(line), ok, readErr
	}
}

// close kills the child and everything it started, and waits for it.
func (c *rpcConn) close() {
	c.closeOnce.Do(func() {
		c.unwatch()
		c.kill()
		_ = c.stdin.Close()
		_ = c.cmd.Wait()
		<-c.done
	})
}

func (c *rpcConn) send(out rpcOut) error {
	if c.version {
		out.JSONRPC = "2.0"
	}
	data, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("encode a message for the agent: %w", err)
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if _, err := c.stdin.Write(append(data, '\n')); err != nil {
		return errAgentExited
	}
	return nil
}

func (c *rpcConn) newID() json.RawMessage {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	id := c.nextID
	c.nextID++
	return strconv.AppendInt(nil, id, 10)
}

// notify sends a message that expects no answer.
func (c *rpcConn) notify(method string, params any) error {
	return c.send(rpcOut{Method: method, Params: params})
}

// request sends a request without waiting for its answer.
func (c *rpcConn) request(method string, params any) (json.RawMessage, error) {
	id := c.newID()
	return id, c.send(rpcOut{ID: id, Method: method, Params: params})
}

// reply answers a request from the child.
func (c *rpcConn) reply(id json.RawMessage, result any) {
	data, err := json.Marshal(result)
	if err != nil {
		c.replyError(id, -32603, "internal error")
		return
	}
	_ = c.send(rpcOut{ID: id, Result: data})
}

// refuseUnknown answers a request we do not serve.
func (c *rpcConn) refuseUnknown(id json.RawMessage) { c.replyError(id, -32601, "not supported") }

func (c *rpcConn) replyError(id json.RawMessage, code int, message string) {
	_ = c.send(rpcOut{ID: id, Error: &rpcError{Code: code, Message: message}})
}

// recv waits for the next message from the child.
func (c *rpcConn) recv(ctx context.Context) (rpcMessage, error) {
	if err := ctx.Err(); err != nil {
		return rpcMessage{}, err
	}
	select {
	case msg, ok := <-c.in:
		if !ok {
			return rpcMessage{}, errAgentExited
		}
		return msg, nil
	case <-ctx.Done():
		return rpcMessage{}, ctx.Err()
	}
}

// call sends a request and waits for its result. Requests and notifications
// that arrive from the child in the meantime go to handle, which must answer
// every request it is given.
func (c *rpcConn) call(ctx context.Context, method string, params any, handle func(rpcMessage)) (json.RawMessage, error) {
	id, err := c.request(method, params)
	if err != nil {
		return nil, err
	}
	for {
		msg, err := c.recv(ctx)
		if err != nil {
			return nil, err
		}
		if !msg.isResponse() {
			handle(msg)
			continue
		}
		if !sameID(msg.ID, id) {
			continue
		}
		if msg.Error != nil {
			return nil, msg.Error
		}
		return msg.Result, nil
	}
}

// setup is call with a time limit, for the steps before a turn starts.
func (c *rpcConn) setup(ctx context.Context, method string, params any, handle func(rpcMessage)) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, rpcStartWithin)
	defer cancel()
	return c.call(ctx, method, params, handle)
}

// drain keeps handling messages for a short while after "stop" was sent,
// until handle reports the child has acknowledged it.
func (c *rpcConn) drain(handle func(rpcMessage) (done bool)) {
	timer := time.NewTimer(rpcStopGrace)
	defer timer.Stop()
	for {
		select {
		case msg, ok := <-c.in:
			if !ok || handle(msg) {
				return
			}
		case <-timer.C:
			return
		}
	}
}

// withStderr adds what the child last wrote to stderr to a sentence for the
// person, as runLines does.
func (c *rpcConn) withStderr(sentence string) error {
	if msg := c.stderr.String(); msg != "" {
		return fmt.Errorf("%s Details: %s", sentence, truncate(msg, 600))
	}
	return errors.New(sentence)
}

func sameID(a, b json.RawMessage) bool {
	return string(bytes.Trim(bytes.TrimSpace(a), `"`)) == string(bytes.Trim(bytes.TrimSpace(b), `"`))
}

// approvalDetailMax bounds the full description of one question.
const approvalDetailMax = 4000

// indentJSON is raw as readable JSON, or "" if it is not JSON.
func indentJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if len(raw) == 0 || json.Indent(&buf, raw, "", "  ") != nil {
		return ""
	}
	return buf.String()
}
