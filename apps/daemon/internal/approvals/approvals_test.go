package approvals

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func post(t *testing.T, ep Endpoint, token, origin, body string) (*http.Response, map[string]any) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, ep.URL, bytes.NewBufferString(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

// answerText digs the JSON decision out of a tools/call reply.
func answerText(t *testing.T, out map[string]any) map[string]any {
	t.Helper()
	result, _ := out["result"].(map[string]any)
	content, _ := result["content"].([]any)
	if len(content) != 1 {
		t.Fatalf("unexpected reply %v", out)
	}
	var d map[string]any
	if err := json.Unmarshal([]byte(content[0].(map[string]any)["text"].(string)), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

const callBash = `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"approve","arguments":{"tool_name":"Bash","input":{"command":"npm test"},"tool_use_id":"t1"}}}`

func TestAgentHandshakeAndAnswers(t *testing.T) {
	var asked []Question
	allow := true
	s, err := Start(func(_ context.Context, q Question) Answer {
		asked = append(asked, q)
		return Answer{Allow: allow, Reason: "Not now."}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep, done, err := s.Open("session-1")
	if err != nil {
		t.Fatal(err)
	}

	_, out := post(t, ep, ep.Token, "", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`)
	if out["result"].(map[string]any)["protocolVersion"] != "2025-03-26" {
		t.Fatalf("initialize: %v", out)
	}
	if resp, _ := post(t, ep, ep.Token, "", `{"jsonrpc":"2.0","method":"notifications/initialized"}`); resp.StatusCode != http.StatusAccepted {
		t.Fatalf("notification status %d", resp.StatusCode)
	}
	_, out = post(t, ep, ep.Token, "", `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := out["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != ToolName {
		t.Fatalf("tools/list: %v", out)
	}

	_, out = post(t, ep, ep.Token, "", callBash)
	d := answerText(t, out)
	if d["behavior"] != "allow" || d["updatedInput"].(map[string]any)["command"] != "npm test" {
		t.Fatalf("allow reply: %v", d)
	}
	if len(asked) != 1 || asked[0].SessionID != "session-1" || asked[0].Tool != "Bash" {
		t.Fatalf("question: %+v", asked)
	}

	allow = false
	_, out = post(t, ep, ep.Token, "", callBash)
	if d := answerText(t, out); d["behavior"] != "deny" || d["message"] != "Not now." {
		t.Fatalf("deny reply: %v", d)
	}

	// Once the run is over its key is worthless.
	done()
	if resp, _ := post(t, ep, ep.Token, "", callBash); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a finished run's key still worked: %d", resp.StatusCode)
	}
}

func TestOnlyTheAgentRunCanAsk(t *testing.T) {
	asked := 0
	s, err := Start(func(context.Context, Question) Answer { asked++; return Answer{Allow: true} })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ep, done, _ := s.Open("session-1")
	defer done()

	if resp, _ := post(t, ep, "", "", callBash); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("no key: %d", resp.StatusCode)
	}
	if resp, _ := post(t, ep, "wrong", "", callBash); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong key: %d", resp.StatusCode)
	}
	// A web page in a browser on this laptop, even one that somehow had the key.
	if resp, _ := post(t, ep, ep.Token, "https://example.com", callBash); resp.StatusCode != http.StatusForbidden {
		t.Errorf("browser request: %d", resp.StatusCode)
	}
	if asked != 0 {
		t.Fatalf("the person was asked %d times by callers that should have been refused", asked)
	}

	// A malformed question is refused without bothering the person.
	_, out := post(t, ep, ep.Token, "", `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"other","arguments":{}}}`)
	if d := answerText(t, out); d["behavior"] != "deny" || asked != 0 {
		t.Fatalf("malformed call: %v asked=%d", d, asked)
	}
}
