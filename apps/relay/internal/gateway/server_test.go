package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"rcagentx/apps/relay/internal/deviceauth"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/protocol"
)

type fakeVerifier map[string]uuid.UUID

func (f fakeVerifier) Verify(token string) (authn.User, error) {
	id, ok := f[token]
	if !ok {
		return authn.User{}, errors.New("bad token")
	}
	return authn.User{ID: id, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

type fakeDevices map[string]deviceauth.Identity

func (f fakeDevices) Authenticate(_ context.Context, token string) (deviceauth.Identity, error) {
	id, ok := f[token]
	if !ok {
		return deviceauth.Identity{}, apperr.Unauthorized("not paired")
	}
	return id, nil
}

func (f fakeDevices) Touch(context.Context, string) (bool, error) { return true, nil }

type harness struct {
	t   *testing.T
	url string
}

func newHarness(t *testing.T, v fakeVerifier, d fakeDevices) *harness {
	gw := NewServer(NewHub(), v, d, []string{"http://app.test"})
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/browser", gw.HandleBrowser)
	mux.HandleFunc("/ws/device", gw.HandleDevice)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &harness{t: t, url: "ws" + strings.TrimPrefix(srv.URL, "http")}
}

func (h *harness) dial(path string, header http.Header) *websocket.Conn {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, h.url+path, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		h.t.Fatalf("dial %s: %v", path, err)
	}
	h.t.Cleanup(func() { ws.CloseNow() })
	return ws
}

func (h *harness) browser(token string) *websocket.Conn {
	h.t.Helper()
	ws := h.dial("/ws/browser", http.Header{"Origin": {"http://app.test"}})
	send(h.t, ws, protocol.TypeAuth, "a1", "", protocol.AuthPayload{Token: token})
	return ws
}

func (h *harness) device(token string) *websocket.Conn {
	h.t.Helper()
	ws := h.dial("/ws/device", http.Header{"Authorization": {"Bearer " + token}})
	if env := recv(h.t, ws); env.Type != protocol.TypeHello {
		h.t.Fatalf("want hello, got %s", env.Type)
	}
	return ws
}

func send(t *testing.T, ws *websocket.Conn, typ, id, deviceID string, payload any) {
	t.Helper()
	env, _ := protocol.New(typ, id, deviceID, payload)
	raw, _ := json.Marshal(env)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageText, raw); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func recv(t *testing.T, ws *websocket.Conn) protocol.Envelope {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return env
}

func TestRoutingAndIsolation(t *testing.T) {
	alice, bob := uuid.New(), uuid.New()
	h := newHarness(t,
		fakeVerifier{"alice-jwt": alice, "bob-jwt": bob},
		fakeDevices{"rcd_alice": {DeviceID: "dev-alice", UserID: alice.String()}})

	laptop := h.device("rcd_alice")

	aliceTab := h.browser("alice-jwt")
	ok := recv(t, aliceTab)
	var authOK protocol.AuthOKPayload
	_ = json.Unmarshal(ok.Payload, &authOK)
	if ok.Type != protocol.TypeAuthOK || len(authOK.Online) != 1 || authOK.Online[0] != "dev-alice" {
		t.Fatalf("alice should see her laptop online, got %s %v", ok.Type, authOK.Online)
	}

	bobTab := h.browser("bob-jwt")
	ok = recv(t, bobTab)
	_ = json.Unmarshal(ok.Payload, &authOK)
	if len(authOK.Online) != 0 {
		t.Fatalf("bob must not see alice's laptop, got %v", authOK.Online)
	}

	// Alice reaches her own laptop.
	send(t, aliceTab, protocol.TypeSessionsList, "r1", "dev-alice", nil)
	if got := recv(t, laptop); got.Type != protocol.TypeSessionsList || got.ID != "r1" {
		t.Fatalf("laptop should receive alice's request, got %+v", got)
	}

	// Bob, naming Alice's device id, is told it is offline and nothing reaches the laptop.
	send(t, bobTab, protocol.TypeSessionPrompt, "r2", "dev-alice", protocol.SessionPrompt{Text: "rm -rf"})
	if got := recv(t, bobTab); got.Type != protocol.TypeError {
		t.Fatalf("bob should get an error, got %+v", got)
	}

	// The next thing the laptop receives must be Alice's request, proving
	// Bob's prompt was never delivered.
	send(t, aliceTab, protocol.TypeAgentsList, "r2b", "dev-alice", nil)
	if got := recv(t, laptop); got.Type != protocol.TypeAgentsList || got.ID != "r2b" {
		t.Fatalf("bob's message leaked to alice's laptop: %+v", got)
	}

	// The laptop's reply goes to Alice only, stamped with the real device id
	// even if the daemon claims another one.
	send(t, laptop, protocol.TypeSessionsListResult, "r1", "dev-someone-else", protocol.SessionsListResult{})
	if got := recv(t, aliceTab); got.Type != protocol.TypeSessionsListResult || got.DeviceID != "dev-alice" {
		t.Fatalf("alice should get the reply stamped dev-alice, got %+v", got)
	}

	// The next thing Bob receives must be the answer to his own request,
	// proving Alice's reply was never delivered to him.
	send(t, bobTab, protocol.TypeSessionsList, "r2c", "dev-alice", nil)
	if got := recv(t, bobTab); got.Type != protocol.TypeError || got.ID != "r2c" {
		t.Fatalf("alice's reply leaked to bob: %+v", got)
	}

	// A browser may not send daemon-only message types.
	send(t, aliceTab, protocol.TypeSessionEvent, "r3", "dev-alice", nil)
	if got := recv(t, aliceTab); got.Type != protocol.TypeError {
		t.Fatalf("want error for disallowed type, got %+v", got)
	}
}

func TestRejectsUnauthenticated(t *testing.T) {
	h := newHarness(t, fakeVerifier{}, fakeDevices{})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Daemon with an unknown token is refused before the upgrade.
	_, resp, err := websocket.Dial(ctx, h.url+"/ws/device", &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer rcd_nope"}}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 for bad device token, got err=%v resp=%v", err, resp)
	}

	// Browser from an origin that is not allowed is refused.
	_, resp, err = websocket.Dial(ctx, h.url+"/ws/browser", &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": {"http://evil.test"}}})
	if err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("want 403 for foreign origin, got err=%v resp=%v", err, resp)
	}

	// Browser with a bad token is closed with the unauthorized code.
	ws := h.browser("garbage")
	_, _, err = ws.Read(ctx)
	if websocket.CloseStatus(err) != closeUnauthorized {
		t.Fatalf("want close %d, got %v", closeUnauthorized, err)
	}
}
