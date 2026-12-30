package support

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"rcagentx/packages/common/breaker"
	"rcagentx/packages/common/observe"
)

const (
	// GeminiBaseURL is Google's endpoint that speaks the chat-completions
	// format, so Gemini and the fallback provider share one client.
	GeminiBaseURL = "https://generativelanguage.googleapis.com/v1beta/openai"
	// DefaultGeminiModel is an alias Google keeps pointed at its current
	// Flash-Lite model: quick enough for a spoken reply, and the model the
	// free tier answers reliably.
	DefaultGeminiModel = "gemini-flash-lite-latest"
	// The fallback defaults to xAI's Grok. Any provider with a
	// chat-completions endpoint works by setting FALLBACK_LLM_BASE_URL.
	DefaultFallbackBaseURL = "https://api.x.ai/v1"
	DefaultFallbackModel   = "grok-4.7"

	// A provider's reply is small; anything larger is not a reply.
	maxProviderBody = 1 << 20
)

// These providers are asked for JSON but do not all enforce a schema, so the
// shape is spelled out and parseAnswer refuses anything else.
const jsonInstruction = `

Answer with one JSON object and nothing else, with exactly these fields:
{"in_scope": true or false, "reply": "your answer as plain text", "show_form": true or false}`

// Compat answers through any provider that offers a chat-completions
// endpoint: Gemini, Grok and others. Like Claude here, it is given no tools
// and no data about any account.
type Compat struct {
	name    string
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
}

// NewCompat builds an assistant for one provider. name is used in logs only.
func NewCompat(name, baseURL, apiKey, model string) *Compat {
	return &Compat{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		model:   model,
		http:    &http.Client{Timeout: replyTimeout, Transport: observe.TracedTransport(nil)},
	}
}

type compatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (c *Compat) Reply(ctx context.Context, turns []Turn) (Answer, error) {
	merged := mergeTurns(turns)
	if len(merged) == 0 {
		return Answer{}, errors.New("support: nothing to answer")
	}
	messages := make([]compatMessage, 0, len(merged)+1)
	messages = append(messages, compatMessage{
		Role:    "system",
		Content: systemPrompt + "\n\n<reference_document>\n" + knowledge + "\n</reference_document>" + jsonInstruction,
	})
	for _, m := range merged {
		role := "user"
		if m.role == roleAssistant {
			role = "assistant"
		}
		messages = append(messages, compatMessage{Role: role, Content: m.text})
	}
	body, err := json.Marshal(map[string]any{
		"model":           c.model,
		"messages":        messages,
		"max_tokens":      maxOutputTokens,
		"response_format": map[string]string{"type": "json_object"},
	})
	if err != nil {
		return Answer{}, err
	}

	ctx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Answer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.http.Do(req)
	if err != nil {
		// The error can carry the address but never the key, which is a header.
		return Answer{}, fmt.Errorf("support: %s request: %w", c.name, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxProviderBody))
	if err != nil {
		return Answer{}, fmt.Errorf("support: %s reply: %w", c.name, err)
	}
	if resp.StatusCode != http.StatusOK {
		// The body is the provider's own error text and is left out of logs.
		return Answer{}, fmt.Errorf("support: %s answered %d", c.name, resp.StatusCode)
	}

	var out struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || len(out.Choices) == 0 {
		return Answer{}, fmt.Errorf("support: %s reply was not in the expected shape", c.name)
	}
	choice := out.Choices[0]
	if choice.FinishReason == "content_filter" {
		// The provider's own safeguards declined the message.
		return Answer{Text: replyOutOfScope, ShowForm: true}, nil
	}
	return parseAnswer(stripFence(choice.Message.Content))
}

// stripFence removes a Markdown code fence some models wrap JSON in.
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimPrefix(s, "json")
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}

// Provider is one assistant and the name it is logged under.
type Provider struct {
	Name      string
	Assistant Assistant
	// Breaker, when set, stops asking this provider for a while after it
	// has failed several times in a row.
	Breaker *breaker.Breaker
}

// NewProvider wraps an assistant with a breaker: after three failures in a
// row it is skipped for a minute, then tried again.
func NewProvider(name string, a Assistant) Provider {
	return Provider{Name: name, Assistant: a, Breaker: breaker.New("support-"+name,
		breaker.Options{Threshold: 3, Cooldown: time.Minute, OnChange: observe.BreakerChanged})}
}

// Chain asks each provider in turn and returns the first answer. A provider
// that is down, out of quota or answers in the wrong shape is skipped, so one
// provider failing does not take the chat down.
type Chain []Provider

func (c Chain) Reply(ctx context.Context, turns []Turn) (Answer, error) {
	var last error = errors.New("support: no provider is set up")
	for i, p := range c {
		start := time.Now()
		var answer Answer
		call := func(ctx context.Context) (err error) {
			answer, err = p.Assistant.Reply(ctx, turns)
			return err
		}
		var err error
		if p.Breaker != nil {
			err = p.Breaker.Do(ctx, call)
		} else {
			err = call(ctx)
		}
		if errors.Is(err, breaker.ErrOpen) {
			// Failing for a while now: go straight to the next provider
			// instead of making the visitor wait for another timeout.
			last = err
			continue
		}
		if err == nil {
			if i > 0 {
				slog.Info("support: answered by a fallback provider", "provider", p.Name)
			}
			return answer, nil
		}
		last = err
		slog.Warn("support: provider failed", "provider", p.Name, "seconds", time.Since(start).Seconds(), "err", err)
		if ctx.Err() != nil {
			break
		}
	}
	return Answer{}, last
}
