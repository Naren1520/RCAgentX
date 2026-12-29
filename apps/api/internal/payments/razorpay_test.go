package payments

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckoutSignature(t *testing.T) {
	const secret = "key-secret-for-tests"
	good := sign(secret, []byte("pay_ABC123456|sub_XYZ123456"))
	if !validCheckout(secret, "pay_ABC123456", "sub_XYZ123456", good) {
		t.Fatal("a genuine signature was refused")
	}
	for name, sig := range map[string]string{
		"another subscription": sign(secret, []byte("pay_ABC123456|sub_OTHER12345")),
		"ids the wrong way":    sign(secret, []byte("sub_XYZ123456|pay_ABC123456")),
		"another secret":       sign("someone-elses-secret", []byte("pay_ABC123456|sub_XYZ123456")),
		"empty":                "",
	} {
		if validCheckout(secret, "pay_ABC123456", "sub_XYZ123456", sig) {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestWebhookSignatureCoversTheExactBody(t *testing.T) {
	const secret = "webhook-secret-for-tests"
	body := []byte(`{"event":"subscription.charged"}`)
	sig := sign(secret, body)
	if !validWebhook(secret, body, sig) {
		t.Fatal("a genuine event was refused")
	}
	if validWebhook(secret, []byte(`{"event":"subscription.charged" }`), sig) {
		t.Error("a changed body was accepted")
	}
	if validWebhook(secret, body, "") || validWebhook("other", body, sig) {
		t.Error("a missing or foreign signature was accepted")
	}
}

func TestNotesAsObjectOrEmptyArray(t *testing.T) {
	var a, b Subscription
	_ = json.Unmarshal([]byte(`{"id":"sub_1","notes":{"user_id":"u","plan_id":"pro"}}`), &a)
	_ = json.Unmarshal([]byte(`{"id":"sub_2","notes":[]}`), &b)
	if a.notes()["user_id"] != "u" || a.notes()["plan_id"] != "pro" {
		t.Errorf("notes: %v", a.notes())
	}
	if len(b.notes()) != 0 {
		t.Errorf("empty notes: %v", b.notes())
	}
}

// standIn is a tiny Razorpay: enough to check what the client sends.
type standIn struct {
	t      *testing.T
	status string // of the subscription
	calls  []string
	bodies []map[string]any
	// refuseCancel makes the first cancel fail the way Razorpay does for a
	// subscription that is not running.
	refuseCancel bool
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if user, pass, ok := r.BasicAuth(); !ok || user != "rzp_test_key" || pass != "secret" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(raw, &body)
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	s.bodies = append(s.bodies, body)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/v1/plans":
		_, _ = w.Write([]byte(`{"id":"plan_TEST123"}`))
	case r.Method == http.MethodPost && r.URL.Path == "/v1/subscriptions":
		_, _ = w.Write([]byte(`{"id":"sub_TEST123456","status":"created","notes":{"user_id":"u1","plan_id":"pro"}}`))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/payments/"):
		_, _ = w.Write([]byte(`{"id":"pay_TEST123456","amount":49900,"currency":"INR","status":"captured","captured":"1","created_at":1798563547,"notes":[]}`))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v1/subscriptions/"):
		_, _ = w.Write([]byte(`{"id":"sub_TEST123456","status":"` + s.status + `","notes":[]}`))
	case strings.HasSuffix(r.URL.Path, "/cancel"):
		if s.refuseCancel && body["cancel_at_cycle_end"] == true {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"code":"BAD_REQUEST_ERROR","description":"Subscription is not cancellable in this status."}}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"sub_TEST123456","status":"cancelled"}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newClient(t *testing.T, s *standIn) *Client {
	t.Helper()
	s.t = t
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	return NewClient(Config{KeyID: "rzp_test_key", KeySecret: "secret", WebhookSecret: "w", BaseURL: srv.URL})
}

func TestClientCreatesAMonthlyPlanAndSubscription(t *testing.T) {
	s := &standIn{}
	c := newClient(t, s)
	id, err := c.CreatePlan(context.Background(), "RCAgentX Pro", "Daily use", 49900, "INR")
	if err != nil || id != "plan_TEST123" {
		t.Fatalf("CreatePlan = %q, %v", id, err)
	}
	item := s.bodies[0]["item"].(map[string]any)
	if s.bodies[0]["period"] != "monthly" || item["amount"] != float64(49900) || item["currency"] != "INR" {
		t.Fatalf("plan body: %v", s.bodies[0])
	}
	sub, err := c.CreateSubscription(context.Background(), id, map[string]string{"user_id": "u1", "plan_id": "pro"})
	if err != nil || sub.ID != "sub_TEST123456" || sub.notes()["user_id"] != "u1" {
		t.Fatalf("CreateSubscription = %+v, %v", sub, err)
	}
	if s.bodies[1]["plan_id"] != "plan_TEST123" || s.bodies[1]["notes"].(map[string]any)["user_id"] != "u1" {
		t.Fatalf("subscription body: %v", s.bodies[1])
	}
}

func TestCancelHandlesWhatIsNotRunning(t *testing.T) {
	// Already over: nothing to cancel, and that is fine.
	over := &standIn{status: rzCancelled, refuseCancel: true}
	if err := newClient(t, over).CancelSubscription(context.Background(), "sub_TEST123456", true); err != nil {
		t.Fatalf("cancelling an ended subscription: %v", err)
	}
	// Failing renewals cannot be cancelled "at period end": stopped now.
	halted := &standIn{status: rzHalted, refuseCancel: true}
	if err := newClient(t, halted).CancelSubscription(context.Background(), "sub_TEST123456", true); err != nil {
		t.Fatalf("cancelling a halted subscription: %v", err)
	}
	if last := halted.bodies[len(halted.bodies)-1]; last["cancel_at_cycle_end"] != false {
		t.Fatalf("expected an immediate cancel last, got %v", halted.calls)
	}
	// Still running and refused: that is a real failure.
	running := &standIn{status: rzActive, refuseCancel: true}
	if err := newClient(t, running).CancelSubscription(context.Background(), "sub_TEST123456", true); err == nil {
		t.Fatal("a refused cancel of a running subscription was reported as done")
	}
}

func TestWrongKeysAreAnErrorWithoutTheSecret(t *testing.T) {
	s := &standIn{}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	c := NewClient(Config{KeyID: "rzp_test_key", KeySecret: "not-the-secret-value", WebhookSecret: "w", BaseURL: srv.URL})
	_, err := c.GetSubscription(context.Background(), "sub_TEST123456")
	if err == nil || strings.Contains(err.Error(), "not-the-secret-value") {
		t.Fatalf("err = %v", err)
	}
}

func TestPaymentIsReadTolerantly(t *testing.T) {
	p, err := newClient(t, &standIn{}).GetPayment(context.Background(), "pay_TEST123456")
	if err != nil || !p.Captured() || p.Amount != 49900 || p.Currency != "INR" || p.CreatedAt == 0 {
		t.Fatalf("GetPayment = %+v, %v", p, err)
	}
	if (Payment{Status: "failed"}).Captured() || (Payment{Status: "authorized"}).Captured() {
		t.Error("a payment that was not captured counts as paid")
	}
}
