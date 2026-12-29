package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"rcagentx/apps/relay/internal/deviceauth"
	"rcagentx/packages/common/protocol"
	"rcagentx/packages/common/voicegrant"
)

// A voice grant reaches the one laptop it names and nothing else.
func TestVoiceGrantIsLimitedToOneLaptop(t *testing.T) {
	alice := uuid.New()
	signer, err := voicegrant.NewSigner(strings.Repeat("k", 32))
	if err != nil {
		t.Fatal(err)
	}
	gw := NewServer(NewHub(),
		GrantVerifier{Users: fakeVerifier{}, Grants: signer},
		fakeDevices{
			"rcd_one": {UserID: alice.String(), DeviceID: "dev-one"},
			"rcd_two": {UserID: alice.String(), DeviceID: "dev-two"},
		},
		[]string{"http://app.test"})
	mux := http.NewServeMux()
	mux.HandleFunc("/ws/browser", gw.HandleBrowser)
	mux.HandleFunc("/ws/device", gw.HandleDevice)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	h := &harness{t: t, url: "ws" + strings.TrimPrefix(srv.URL, "http")}

	one, two := h.device("rcd_one"), h.device("rcd_two")

	grant, _ := signer.Sign(alice.String(), "dev-one", time.Minute)
	// The voice agent is a server, so it sends no Origin header.
	voice := h.dial("/ws/browser", nil)
	send(t, voice, protocol.TypeAuth, "a1", "", protocol.AuthPayload{Token: grant})
	ok := recv(t, voice)
	if ok.Type != protocol.TypeAuthOK || strings.Contains(string(ok.Payload), "dev-two") || !strings.Contains(string(ok.Payload), "dev-one") {
		t.Fatalf("auth.ok should list only dev-one: %s %s", ok.Type, ok.Payload)
	}

	// Its own laptop: delivered.
	send(t, voice, protocol.TypeSessionsList, "r1", "dev-one", nil)
	if env := recv(t, one); env.Type != protocol.TypeSessionsList || env.ID != "r1" {
		t.Fatalf("dev-one should get the request, got %s", env.Type)
	}

	// Answering an agent's permission request is for the person, not the
	// voice assistant: refused even for its own laptop, and never delivered.
	send(t, voice, protocol.TypePermissionDecision, "p1", "dev-one", protocol.PermissionDecision{ID: "x", SessionID: "y", Allow: true})
	if env := recv(t, voice); env.Type != protocol.TypeError || env.ID != "p1" || !strings.Contains(string(env.Payload), "forbidden") {
		t.Fatalf("want forbidden error for a permission answer, got %s %s", env.Type, env.Payload)
	}

	// The same account's other laptop: refused, and never delivered.
	send(t, voice, protocol.TypeSessionsList, "r2", "dev-two", nil)
	if env := recv(t, voice); env.Type != protocol.TypeError || env.ID != "r2" || !strings.Contains(string(env.Payload), "forbidden") {
		t.Fatalf("want forbidden error, got %s %s", env.Type, env.Payload)
	}

	// Messages from the other laptop are not shown to the voice agent: the
	// next thing it sees must be the message from its own laptop.
	send(t, two, protocol.TypeSessionUpdated, "", "", protocol.Session{ID: "other"})
	send(t, one, protocol.TypeSessionUpdated, "", "", protocol.Session{ID: "mine"})
	if env := recv(t, voice); env.DeviceID != "dev-one" || !strings.Contains(string(env.Payload), "mine") {
		t.Fatalf("voice agent saw a message from %q: %s", env.DeviceID, env.Payload)
	}

	// A forged or expired grant is rejected like any bad token.
	for name, token := range map[string]string{
		"forged":  strings.TrimSuffix(grant, grant[len(grant)-4:]) + "AAAA",
		"expired": func() string { g, _ := signer.Sign(alice.String(), "dev-one", -time.Second); return g }(),
	} {
		bad := h.dial("/ws/browser", nil)
		send(t, bad, protocol.TypeAuth, "a1", "", protocol.AuthPayload{Token: token})
		if _, _, err := bad.Read(t.Context()); err == nil || !strings.Contains(err.Error(), "4001") {
			t.Fatalf("%s grant: want close 4001, got %v", name, err)
		}
	}
	_ = deviceauth.Identity{}
}
