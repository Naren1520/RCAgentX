package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"

	"rcagentx/apps/daemon/internal/approvals"

	"rcagentx/packages/common/protocol"
)

// Claude drives Claude Code through its headless mode
// (`claude -p --output-format stream-json`).
type Claude struct{}

func (c *Claude) Info(ctx context.Context) protocol.Agent {
	return detect(ctx, "claude", "Claude Code", "claude")
}

var claudeSessionID = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

type claudeLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	IsError   bool   `json:"is_error"`
	Result    string `json:"result"`
	Message   struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func (c *Claude) Run(ctx context.Context, req RunRequest, emit Emit) (string, error) {
	mode := "default"
	if req.Mode == ModeAcceptEdits {
		mode = "acceptEdits"
	}
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--permission-mode", mode}
	if req.ResumeID != "" {
		if !claudeSessionID.MatchString(req.ResumeID) {
			return "", errors.New("saved conversation id is not valid; start a new session")
		}
		args = append(args, "--resume", req.ResumeID)
	}

	if req.Mode == ModeAsk && req.Approval != nil {
		config, err := writeApprovalConfig(*req.Approval)
		if err != nil {
			return "", err
		}
		defer os.Remove(config)
		args = append(args, "--mcp-config", config,
			"--permission-prompt-tool", "mcp__"+approvals.ServerName+"__"+approvals.ToolName)
	}

	resumeID := req.ResumeID
	var failure string
	err := runLines(ctx, req.WorkDir, "claude", args, req.Prompt, func(raw []byte) {
		var line claudeLine
		if json.Unmarshal(raw, &line) != nil {
			return // not JSON: ignore rather than fail the whole turn
		}
		if line.SessionID != "" {
			resumeID = line.SessionID
		}
		switch line.Type {
		case "assistant":
			for _, block := range line.Message.Content {
				switch block.Type {
				case "text":
					if block.Text != "" {
						emit(protocol.KindAssistant, truncate(block.Text, maxEventText), "")
					}
				case "tool_use":
					emit(protocol.KindTool, describeInput(block.Input), block.Name)
				}
			}
		case "result":
			if line.IsError {
				failure = line.Result
				if failure == "" {
					failure = "The agent stopped with an error (" + line.Subtype + ")."
				}
			}
		}
	})
	// Prefer the agent's own explanation over a bare exit status.
	if failure != "" && !errors.Is(err, context.Canceled) {
		return resumeID, errors.New(truncate(failure, 600))
	}
	return resumeID, err
}

// writeApprovalConfig writes the file that tells Claude Code where to send
// its permission questions. It holds this run's key, so only this user can
// read it and it is deleted when the run ends. The key goes in a file, not on
// the command line, where other programs on the laptop could see it.
func writeApprovalConfig(a Approval) (string, error) {
	data, err := json.Marshal(map[string]any{"mcpServers": map[string]any{
		approvals.ServerName: map[string]any{
			"type":    "http",
			"url":     a.URL,
			"headers": map[string]string{"Authorization": "Bearer " + a.Token},
			// Claude Code waits this long for an answer; ours comes sooner.
			"timeout": int((approvals.AnswerWithin + approvals.Grace).Milliseconds()),
		},
	}})
	if err != nil {
		return "", fmt.Errorf("prepare approvals: %w", err)
	}
	f, err := os.CreateTemp("", "rcagentx-approvals-*.json") // created readable by this user only
	if err != nil {
		return "", fmt.Errorf("prepare approvals: %w", err)
	}
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("prepare approvals: %w", errors.Join(werr, cerr))
	}
	return f.Name(), nil
}

// DescribeInput is the one-line summary of a tool call shown on a phone.
func DescribeInput(raw json.RawMessage) string { return describeInput(raw) }

// describeInput picks the one field of a tool call worth showing on a phone.
func describeInput(raw json.RawMessage) string {
	var in map[string]any
	if json.Unmarshal(raw, &in) != nil {
		return ""
	}
	for _, key := range []string{"command", "file_path", "path", "pattern", "url", "query", "description"} {
		if s, ok := in[key].(string); ok && s != "" {
			return truncate(s, 240)
		}
	}
	return ""
}
