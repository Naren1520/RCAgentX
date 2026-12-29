package voice

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"rcagentx/apps/api/internal/billing"
	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/voicegrant"
)

const (
	user   = "11111111-1111-1111-1111-111111111111"
	device = "22222222-2222-2222-2222-222222222222"
)

type fakeMeter struct {
	call      billing.Call
	startErr  error
	open      map[string]string // room -> owner
	ended     []string
	cancelled []string
}

func (m *fakeMeter) StartCall(_ context.Context, userID, _, room string) (billing.Call, error) {
	if m.startErr != nil {
		return billing.Call{}, m.startErr
	}
	m.open[room] = userID
	return m.call, nil
}
func (m *fakeMeter) CancelCall(_ context.Context, room string) {
	m.cancelled = append(m.cancelled, room)
}
func (m *fakeMeter) OwnsOpenCall(_ context.Context, userID, room string) (bool, error) {
	return m.open[room] == userID, nil
}
func (m *fakeMeter) EndCall(_ context.Context, room string) error {
	m.ended = append(m.ended, room)
	delete(m.open, room)
	return nil
}

type fakeRooms struct {
	closed []string
	err    error
}

func (r *fakeRooms) Close(_ context.Context, room string) error {
	r.closed = append(r.closed, room)
	return r.err
}

type fakeDevices struct{}

func (fakeDevices) NameFor(context.Context, string, string) (string, error) {
	return "Work laptop", nil
}

func newService(t *testing.T, m *fakeMeter, r *fakeRooms) *Service {
	t.Helper()
	signer, err := voicegrant.NewSigner("0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{LiveKitURL: "ws://localhost:7880", LiveKitKey: "devkey", LiveKitSecret: "0123456789abcdef0123456789abcdef"}
	return NewService(cfg, signer, fakeDevices{}, m, r)
}

func code(err error) string {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestStartUsesThePlansCallLengthAndClosesAnEarlierCall(t *testing.T) {
	m := &fakeMeter{call: billing.Call{MaxSeconds: 240, Replaced: []string{"call-old"}}, open: map[string]string{}}
	r := &fakeRooms{}
	s, err := newService(t, m, r).Start(context.Background(), user, device)
	if err != nil {
		t.Fatal(err)
	}
	if s.MaxSeconds != 240 || !roomName.MatchString(s.Room) || s.Token == "" {
		t.Fatalf("unexpected session %+v", s)
	}
	if len(r.closed) != 1 || r.closed[0] != "call-old" {
		t.Fatalf("the earlier call was not closed: %v", r.closed)
	}
}

func TestStartIsRefusedWhenThePlanSaysNo(t *testing.T) {
	limit := apperr.New(http.StatusPaymentRequired, "voice_limit", "used up")
	m := &fakeMeter{startErr: limit, open: map[string]string{}}
	if _, err := newService(t, m, &fakeRooms{}).Start(context.Background(), user, device); code(err) != "voice_limit" {
		t.Fatalf("got %v", err)
	}
}

func TestEndClosesTheRoomBeforeTheClockStops(t *testing.T) {
	const room = "call-33333333-3333-3333-3333-333333333333"
	m := &fakeMeter{open: map[string]string{room: user}}
	r := &fakeRooms{}
	svc := newService(t, m, r)

	// Someone else's call: nothing happens and nothing is revealed.
	if err := svc.End(context.Background(), "99999999-9999-9999-9999-999999999999", room); err != nil || len(r.closed) != 0 || len(m.ended) != 0 {
		t.Fatalf("another account could end the call: err=%v closed=%v ended=%v", err, r.closed, m.ended)
	}
	// If the room cannot be closed the time keeps counting.
	r.err = errors.New("voice server down")
	if err := svc.End(context.Background(), user, room); code(err) != "voice_unavailable" || len(m.ended) != 0 {
		t.Fatalf("clock stopped although the call may still be running: err=%v ended=%v", err, m.ended)
	}
	r.err = nil
	if err := svc.End(context.Background(), user, room); err != nil || len(m.ended) != 1 {
		t.Fatalf("End = %v, ended=%v", err, m.ended)
	}
	if err := svc.End(context.Background(), user, "not-a-room"); err == nil {
		t.Fatal("a malformed room name was accepted")
	}
}

func signedEvent(t *testing.T, body, key, secret string, expires time.Time) *http.Request {
	t.Helper()
	sum := sha256.Sum256([]byte(body))
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": key, "exp": expires.Unix(), "sha256": base64.StdEncoding.EncodeToString(sum[:]),
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodPost, "/v1/voice/webhook", strings.NewReader(body))
	r.Header.Set("Authorization", token)
	return r
}

func TestWebhookOnlyAcceptsEventsSignedByTheVoiceServer(t *testing.T) {
	const key, secret = "devkey", "0123456789abcdef0123456789abcdef"
	const body = `{"event":"room_finished","room":{"name":"call-33333333-3333-3333-3333-333333333333"}}`
	soon := time.Now().Add(time.Minute)

	event, err := readWebhook(signedEvent(t, body, key, secret, soon), key, secret)
	if err != nil || event.Event != "room_finished" || !roomName.MatchString(event.Room.Name) {
		t.Fatalf("genuine event refused: %+v, %v", event, err)
	}

	for name, r := range map[string]*http.Request{
		"wrong secret": signedEvent(t, body, key, "another-secret-another-secret-123", soon),
		"wrong key":    signedEvent(t, body, "otherkey", secret, soon),
		"expired":      signedEvent(t, body, key, secret, time.Now().Add(-time.Minute)),
	} {
		if _, err := readWebhook(r, key, secret); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// A valid signature reused on a different body.
	swapped := signedEvent(t, body, key, secret, soon)
	swapped.Body = io.NopCloser(strings.NewReader(`{"event":"room_finished","room":{"name":"call-44444444-4444-4444-4444-444444444444"}}`))
	if _, err := readWebhook(swapped, key, secret); err == nil {
		t.Error("altered body: accepted")
	}
	unsigned, _ := http.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	if _, err := readWebhook(unsigned, key, secret); err == nil {
		t.Error("unsigned: accepted")
	}
}
