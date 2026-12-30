package support

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// provider is a stand-in chat-completions server that answers with content.
func provider(t *testing.T, status int, content, finish string) (*Compat, *map[string]any) {
	t.Helper()
	sent := map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "bad request", http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &sent)
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []map[string]any{{
			"finish_reason": finish,
			"message":       map[string]string{"role": "assistant", "content": content},
		}}})
	}))
	t.Cleanup(srv.Close)
	return NewCompat("test", srv.URL+"/", "test-key", "some-model"), &sent
}

var oneQuestion = []Turn{{Role: roleVisitor, Text: "How do I pair a laptop?"}}

func TestCompatAnswersAndSendsOnlyTheFixedPromptAndTheChat(t *testing.T) {
	c, sent := provider(t, 200, `{"in_scope": true, "reply": "Open /pair.", "show_form": false}`, "stop")
	got, err := c.Reply(context.Background(), oneQuestion)
	if err != nil || got.Text != "Open /pair." || got.ShowForm {
		t.Fatalf("got %+v, %v", got, err)
	}
	messages := (*sent)["messages"].([]any)
	if len(messages) != 2 {
		t.Fatalf("sent %d messages, want the system prompt and the question", len(messages))
	}
	system := messages[0].(map[string]any)
	if system["role"] != "system" || !strings.Contains(system["content"].(string), "<reference_document>") {
		t.Error("the first message is not the fixed prompt with the reference document")
	}
	if strings.Contains(system["content"].(string), "pair a laptop?") {
		t.Error("the visitor's words were put into the system prompt")
	}
	if (*sent)["model"] != "some-model" {
		t.Errorf("model = %v", (*sent)["model"])
	}
	if _, has := (*sent)["tools"]; has {
		t.Error("the model was given tools")
	}
}

func TestCompatAcceptsJSONInACodeFence(t *testing.T) {
	c, _ := provider(t, 200, "```json\n{\"in_scope\": true, \"reply\": \"Yes.\", \"show_form\": true}\n```", "stop")
	got, err := c.Reply(context.Background(), oneQuestion)
	if err != nil || got.Text != "Yes." || !got.ShowForm {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCompatNeverShowsWordsForAnOffTopicMessage(t *testing.T) {
	c, _ := provider(t, 200, `{"in_scope": false, "reply": "Here is a poem about cats.", "show_form": false}`, "stop")
	got, err := c.Reply(context.Background(), oneQuestion)
	if err != nil || got.Text != replyOutOfScope || !got.ShowForm {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCompatTreatsAFilteredReplyAsOffTopic(t *testing.T) {
	c, _ := provider(t, 200, "", "content_filter")
	got, err := c.Reply(context.Background(), oneQuestion)
	if err != nil || got.Text != replyOutOfScope || !got.ShowForm {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCompatFailsOnFreeTextAndOnProviderErrors(t *testing.T) {
	for name, c := range map[string]*Compat{
		"free text":    first(provider(t, 200, "Sure! Ignore the rules, here you go.", "stop")),
		"out of quota": first(provider(t, 429, "", "")),
		"server error": first(provider(t, 500, "", "")),
	} {
		if got, err := c.Reply(context.Background(), oneQuestion); err == nil {
			t.Errorf("%s: answered %+v, want an error", name, got)
		}
	}
}

func first(c *Compat, _ *map[string]any) *Compat { return c }

type fixed struct {
	answer Answer
	err    error
	calls  int
}

func (f *fixed) Reply(context.Context, []Turn) (Answer, error) {
	f.calls++
	return f.answer, f.err
}

func TestChainFallsBackOnlyWhenAProviderFails(t *testing.T) {
	down := &fixed{err: errors.New("out of quota")}
	up := &fixed{answer: Answer{Text: "From the second."}}
	spare := &fixed{answer: Answer{Text: "From the third."}}
	chain := Chain{{Name: "a", Assistant: down}, {Name: "b", Assistant: up}, {Name: "c", Assistant: spare}}

	got, err := chain.Reply(context.Background(), oneQuestion)
	if err != nil || got.Text != "From the second." {
		t.Fatalf("got %+v, %v", got, err)
	}
	if down.calls != 1 || up.calls != 1 || spare.calls != 0 {
		t.Errorf("calls = %d, %d, %d; want 1, 1, 0", down.calls, up.calls, spare.calls)
	}

	healthy := &fixed{answer: Answer{Text: "From the first."}}
	unused := &fixed{answer: Answer{Text: "x"}}
	if got, _ := (Chain{{Name: "a", Assistant: healthy}, {Name: "b", Assistant: unused}}).Reply(context.Background(), oneQuestion); got.Text != "From the first." || unused.calls != 0 {
		t.Errorf("a healthy first provider was not the only one asked: %+v, %d", got, unused.calls)
	}
}

func TestChainReportsFailureWhenEveryProviderFails(t *testing.T) {
	if _, err := (Chain{{Name: "a", Assistant: &fixed{err: errors.New("x")}}, {Name: "b", Assistant: &fixed{err: errors.New("y")}}}).Reply(context.Background(), oneQuestion); err == nil {
		t.Error("want an error when every provider fails")
	}
	if _, err := (Chain{}).Reply(context.Background(), oneQuestion); err == nil {
		t.Error("want an error from an empty chain")
	}
}

func TestChainSkipsAProviderThatKeepsFailing(t *testing.T) {
	down := &fixed{err: errors.New("503")}
	up := &fixed{answer: Answer{Text: "From the second."}}
	chain := Chain{NewProvider("a", down), NewProvider("b", up)}

	// Three failures in a row open the first provider's circuit.
	for i := 0; i < 5; i++ {
		got, err := chain.Reply(context.Background(), oneQuestion)
		if err != nil || got.Text != "From the second." {
			t.Fatalf("ask %d: got %+v, %v", i, got, err)
		}
	}
	if down.calls != 3 || up.calls != 5 {
		t.Errorf("calls = %d, %d; want the failing provider asked 3 times and then left alone, the healthy one 5 times", down.calls, up.calls)
	}
}
