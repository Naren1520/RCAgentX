// Package agents runs coding agents installed on this laptop. Each agent is
// an Adapter; adding a new agent means adding one file and registering it.
package agents

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"rcagentx/apps/daemon/internal/approvals"
	"rcagentx/packages/common/protocol"
)

// Permission modes. The mode is chosen on the laptop when the daemon starts
// and cannot be changed remotely, so a stolen phone session cannot grant an
// agent more power than the laptop's owner allowed.
const (
	ModeReadOnly    = "read-only"    // the agent can read and answer, not change anything
	ModeAcceptEdits = "accept-edits" // the agent may edit files in the work folder
	// ModeAsk: the agent asks the person, on their phone, before each action
	// that needs permission. An action that cannot be asked about is refused.
	ModeAsk = "ask"
)

// ValidMode reports whether m is a supported permission mode.
func ValidMode(m string) bool { return m == ModeReadOnly || m == ModeAcceptEdits || m == ModeAsk }

// Approval is where an agent run sends its permission questions.
type Approval struct {
	URL   string // on this machine only
	Token string // works for this run only
}

// RunRequest is one prompt for an agent.
type RunRequest struct {
	Prompt   string
	WorkDir  string
	Mode     string
	ResumeID string // the agent's own conversation id from an earlier turn
	// Approval is set in ModeAsk when questions can be put to the person. It
	// is the local endpoint Claude Code sends its questions to.
	Approval *Approval
	// Ask is set in ModeAsk. Adapters that talk to their agent directly call
	// it for each action that needs permission; the session it is about is
	// already filled in. Nil means nobody can be asked, so the action must be
	// refused.
	Ask approvals.Asker
}

// Emit reports progress while the agent works.
type Emit func(kind, text, tool string)

// Adapter runs one kind of coding agent.
type Adapter interface {
	Info(ctx context.Context) protocol.Agent
	// Run sends the prompt and blocks until the agent finishes the turn. It
	// returns the id to pass as ResumeID next time.
	Run(ctx context.Context, req RunRequest, emit Emit) (resumeID string, err error)
}

// Registry is the set of agents this daemon knows about.
type Registry struct {
	adapters map[string]Adapter
	order    []string
}

func NewRegistry() *Registry {
	r := &Registry{adapters: map[string]Adapter{}}
	r.add("claude", &Claude{})
	r.add("codex", &Codex{})
	r.add("kiro", NewKiro())
	for _, a := range acpAgents() {
		r.add(a.Name, a)
	}
	return r
}

// NewRegistryWith builds a registry from the given adapters (used in tests).
func NewRegistryWith(adapters map[string]Adapter) *Registry {
	r := &Registry{adapters: map[string]Adapter{}}
	for name, a := range adapters {
		r.add(name, a)
	}
	return r
}

func (r *Registry) add(name string, a Adapter) {
	r.adapters[name] = a
	r.order = append(r.order, name)
}

func (r *Registry) Get(name string) (Adapter, bool) {
	a, ok := r.adapters[name]
	return a, ok
}

// List describes every known agent and whether it is installed. The agents
// are looked up side by side: asking each for its version one after another
// takes far too long once there are many.
func (r *Registry) List(ctx context.Context) []protocol.Agent {
	out := make([]protocol.Agent, len(r.order))
	var wg sync.WaitGroup
	for i, name := range r.order {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = r.adapters[name].Info(ctx)
		}()
	}
	wg.Wait()
	return out
}

var (
	detectMu    sync.Mutex
	detectCache = map[string]detected{}
)

type detected struct {
	agent protocol.Agent
	at    time.Time
}

// detect fills in availability and version for a CLI agent. Results are
// cached briefly because asking a CLI for its version can take seconds.
func detect(ctx context.Context, name, label, binary string) protocol.Agent {
	detectMu.Lock()
	d, ok := detectCache[name]
	detectMu.Unlock()
	if ok && time.Since(d.at) < time.Minute {
		return d.agent
	}
	a := probe(ctx, name, label, binary)
	detectMu.Lock()
	detectCache[name] = detected{agent: a, at: time.Now()}
	detectMu.Unlock()
	return a
}

func probe(ctx context.Context, name, label, binary string) protocol.Agent {
	a := protocol.Agent{Name: name, Label: label}
	path, err := exec.LookPath(binary)
	if err != nil {
		a.Note = "Not installed on this laptop."
		return a
	}
	a.Available = true
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	version := exec.CommandContext(ctx, path, "--version")
	noWindow(version)
	out, err := version.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		// Some tools leave a stand-in on PATH that only says how to install them.
		said := strings.ToLower(string(out) + string(exit.Stderr))
		if exit.ExitCode() == 127 || strings.Contains(said, "was not found") || strings.Contains(said, "is not installed") {
			return protocol.Agent{Name: name, Label: label, Note: "Not installed on this laptop."}
		}
	}
	if err == nil {
		a.Version = firstLine(string(out))
	}
	return a
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	return truncate(s, 80)
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// maxEventText keeps one event well under the relay's message size limit.
const maxEventText = 24 * 1024

// tailBuffer keeps the last n bytes written, for error reports from stderr.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	n   int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.n {
		t.buf = t.buf[len(t.buf)-t.n:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return strings.TrimSpace(string(t.buf))
}

// runLines starts an agent CLI with the prompt on stdin and calls onLine for
// every line of its output. Passing the prompt on stdin, never as an
// argument, means prompt text can never be interpreted as a flag or by a
// shell.
func runLines(ctx context.Context, dir, binary string, args []string, prompt string, onLine func([]byte)) error {
	path, err := exec.LookPath(binary)
	if err != nil {
		return fmt.Errorf("%s is not installed on this laptop", binary)
	}
	cmd := exec.CommandContext(ctx, path, args...)
	noWindow(cmd)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt)
	stderr := &tailBuffer{n: 4096}
	cmd.Stderr = stderr
	killTree(cmd) // stopping must also stop whatever the agent spawned
	cmd.WaitDelay = 5 * time.Second

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("start %s: %w", binary, err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", binary, err)
	}

	reader := bufio.NewReaderSize(stdout, 64*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			onLine(line)
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				_ = cmd.Process.Kill()
			}
			break
		}
	}

	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		if msg := stderr.String(); msg != "" {
			return fmt.Errorf("%s failed: %s", binary, truncate(msg, 600))
		}
		return fmt.Errorf("%s failed: %w", binary, err)
	}
	return nil
}
