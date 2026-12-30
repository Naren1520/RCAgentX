package support

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Turn is one earlier message of a chat, as the assistant is shown it.
type Turn struct {
	Role string // roleVisitor or roleAssistant
	Text string
}

// Answer is what the visitor is shown.
type Answer struct {
	Text string
	// ShowForm asks the page to offer the contact form with this answer.
	ShowForm bool
}

// Assistant writes the next answer of a chat.
type Assistant interface {
	Reply(ctx context.Context, turns []Turn) (Answer, error)
}

const (
	// DefaultModel is the Claude model used when SUPPORT_MODEL is not set.
	DefaultModel = "claude-opus-5-6"

	replyTimeout  = 45 * time.Second
	maxReplyRunes = 1500
	// Room for the model's own reasoning as well as the short answer.
	maxOutputTokens = 2048
)

// replySchema is the only shape the model may answer in. The API enforces it,
// so a reply is always these three fields and never free text.
var replySchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"in_scope":  map[string]any{"type": "boolean"},
		"reply":     map[string]any{"type": "string"},
		"show_form": map[string]any{"type": "boolean"},
	},
	"required":             []string{"in_scope", "reply", "show_form"},
	"additionalProperties": false,
}

// Claude answers with a Claude model. It is given no tools and no data about
// any account: all it can do is write text from the reference document.
type Claude struct {
	client anthropic.Client
	model  string
}

// NewClaude builds the assistant. baseURL is empty except in tests.
func NewClaude(apiKey, model, baseURL string) *Claude {
	opts := []option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(1)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	if model == "" {
		model = DefaultModel
	}
	return &Claude{client: anthropic.NewClient(opts...), model: model}
}

func (c *Claude) Reply(ctx context.Context, turns []Turn) (Answer, error) {
	messages := toMessages(turns)
	if len(messages) == 0 {
		return Answer{}, errors.New("support: nothing to answer")
	}
	ctx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()

	resp, err := c.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: maxOutputTokens,
		// The instructions and the reference document are identical for every
		// chat, so they are cached and later requests pay a fraction for them.
		System: []anthropic.TextBlockParam{{
			Text:         systemPrompt + "\n\n<reference_document>\n" + knowledge + "\n</reference_document>",
			CacheControl: anthropic.NewCacheControlEphemeralParam(),
		}},
		Messages: messages,
		OutputConfig: anthropic.OutputConfigParam{
			Effort: anthropic.OutputConfigEffortLow,
			Format: anthropic.JSONOutputFormatParam{Schema: replySchema},
		},
	})
	if err != nil {
		return Answer{}, fmt.Errorf("support: model request: %w", err)
	}

	switch resp.StopReason {
	case anthropic.StopReasonEndTurn:
	case anthropic.StopReasonRefusal:
		// The model's own safeguards declined the message.
		return Answer{Text: replyOutOfScope, ShowForm: true}, nil
	default:
		return Answer{}, fmt.Errorf("support: model stopped with %q", resp.StopReason)
	}

	var raw strings.Builder
	for _, block := range resp.Content {
		if text, ok := block.AsAny().(anthropic.TextBlock); ok {
			raw.WriteString(text.Text)
		}
	}
	return parseAnswer(raw.String())
}

// parseAnswer turns the model's JSON into what the visitor sees. A message
// the model judged to be about something else never shows the model's words:
// the visitor gets a fixed sentence, whatever the model wrote.
func parseAnswer(raw string) (Answer, error) {
	var out struct {
		InScope  *bool  `json:"in_scope"`
		Reply    string `json:"reply"`
		ShowForm bool   `json:"show_form"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out.InScope == nil {
		return Answer{}, errors.New("support: model reply was not in the expected shape")
	}
	if !*out.InScope {
		return Answer{Text: replyOutOfScope, ShowForm: true}, nil
	}
	text := cleanReply(out.Reply)
	if text == "" {
		return Answer{}, errors.New("support: model reply was empty")
	}
	return Answer{Text: text, ShowForm: out.ShowForm}, nil
}

// cleanReply keeps a reply to printable text of a sensible length.
func cleanReply(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) || r == utf8.RuneError {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) > maxReplyRunes {
		s = strings.TrimSpace(string([]rune(s)[:maxReplyRunes])) + "…"
	}
	return s
}

// mergedTurn is one message as a model is sent it.
type mergedTurn struct {
	role string
	text string
}

// mergeTurns lays earlier turns out the way a model needs them: starting
// with the visitor, strictly alternating, and ending with the visitor.
func mergeTurns(turns []Turn) []mergedTurn {
	var list []mergedTurn
	for _, t := range turns {
		if strings.TrimSpace(t.Text) == "" {
			continue
		}
		if len(list) == 0 && t.Role != roleVisitor {
			continue
		}
		if n := len(list); n > 0 && list[n-1].role == t.Role {
			list[n-1].text += "\n\n" + t.Text
			continue
		}
		list = append(list, mergedTurn{t.Role, t.Text})
	}
	for len(list) > 0 && list[len(list)-1].role != roleVisitor {
		list = list[:len(list)-1]
	}
	return list
}

func toMessages(turns []Turn) []anthropic.MessageParam {
	list := mergeTurns(turns)
	out := make([]anthropic.MessageParam, 0, len(list))
	for _, m := range list {
		block := anthropic.NewTextBlock(m.text)
		if m.role == roleVisitor {
			out = append(out, anthropic.NewUserMessage(block))
		} else {
			out = append(out, anthropic.NewAssistantMessage(block))
		}
	}
	return out
}
