package agents

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"

	"rcagentx/packages/common/protocol"
)

// Codex drives the OpenAI Codex CLI. In "read-only" and "accept-edits" it
// uses `codex exec --json`, which runs a turn without stopping. In "ask" it
// uses `codex app-server` (see codex_appserver.go), which asks before each
// action that needs permission.
//
// NOTE: both paths are written from the documentation (the JSONL event
// format of `codex exec`, and the app-server protocol) and have not yet been
// run against a real Codex install. Verify the flags, method names and event
// names against one before relying on them.
type Codex struct {
	launch *launcher // tests only: the program to start instead of codex
}

func (c *Codex) Info(ctx context.Context) protocol.Agent {
	a := detect(ctx, "codex", "Codex", "codex")
	if a.Available {
		a.Note = "Experimental."
	}
	return a
}

var codexThreadID = regexp.MustCompile(`^[0-9a-zA-Z_-]{8,64}$`)

type codexLine struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Message  string `json:"message"`
	Item     struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
	} `json:"item"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (c *Codex) Run(ctx context.Context, req RunRequest, emit Emit) (string, error) {
	if req.Mode == ModeAsk {
		return c.runAppServer(ctx, req, emit)
	}
	sandbox := "read-only"
	if req.Mode == ModeAcceptEdits {
		sandbox = "workspace-write"
	}
	args := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", sandbox}
	if req.ResumeID != "" {
		if !codexThreadID.MatchString(req.ResumeID) {
			return "", errors.New("saved conversation id is not valid; start a new session")
		}
		args = append(args, "resume", req.ResumeID)
	}
	args = append(args, "-") // read the prompt from stdin

	resumeID := req.ResumeID
	var failure string
	err := runLines(ctx, req.WorkDir, "codex", args, req.Prompt, func(raw []byte) {
		var line codexLine
		if json.Unmarshal(raw, &line) != nil {
			return
		}
		switch line.Type {
		case "thread.started":
			if line.ThreadID != "" {
				resumeID = line.ThreadID
			}
		case "item.completed":
			switch line.Item.Type {
			case "agent_message":
				if line.Item.Text != "" {
					emit(protocol.KindAssistant, truncate(line.Item.Text, maxEventText), "")
				}
			case "command_execution":
				emit(protocol.KindTool, truncate(line.Item.Command, 240), "shell")
			}
		case "turn.failed":
			failure = line.Error.Message
		case "error":
			failure = line.Message
		}
	})
	if err != nil {
		return resumeID, err
	}
	if failure != "" {
		return resumeID, errors.New(truncate(failure, 600))
	}
	return resumeID, nil
}
