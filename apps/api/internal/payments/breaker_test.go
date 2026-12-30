package payments

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"rcagentx/packages/common/breaker"
	"rcagentx/packages/common/jobs"
)

func TestClientStopsCallingRazorpayWhileItIsDown(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	c := NewClient(Config{KeyID: "k", KeySecret: "s", WebhookSecret: "w", BaseURL: srv.URL})

	for i := 0; i < 5; i++ {
		if _, err := c.GetSubscription(context.Background(), "sub_TEST123456"); err == nil {
			t.Fatal("want an error from a 503")
		}
	}
	_, err := c.GetSubscription(context.Background(), "sub_TEST123456")
	if !errors.Is(err, breaker.ErrOpen) {
		t.Fatalf("sixth call: got %v, want the open circuit", err)
	}
	if hits.Load() != 5 {
		t.Fatalf("Razorpay was called %d times, want 5", hits.Load())
	}
}

// Razorpay saying no to one request says nothing about its health.
func TestRefusalsDoNotOpenTheCircuit(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"BAD_REQUEST_ERROR","description":"no"}}`))
	}))
	t.Cleanup(srv.Close)
	c := NewClient(Config{KeyID: "k", KeySecret: "s", WebhookSecret: "w", BaseURL: srv.URL})
	for i := 0; i < 8; i++ {
		_, _ = c.GetSubscription(context.Background(), "sub_TEST123456")
	}
	if hits.Load() != 8 {
		t.Fatalf("called %d times, want all 8 to go through", hits.Load())
	}
}

func TestInvoiceJobRejectsABadPayloadForGood(t *testing.T) {
	s := &Service{}
	for _, payload := range []string{`not json`, `{}`, `{"subscription":"sub_1","payment":"../etc"}`} {
		err := s.IssueInvoiceJob(context.Background(), jobs.Job{Payload: []byte(payload)})
		if err == nil {
			t.Fatalf("%s: want an error", payload)
		}
		// A permanent error is buried, not retried.
		type unwrapper interface{ Unwrap() error }
		if _, ok := err.(unwrapper); !ok {
			t.Fatalf("%s: error is not marked permanent: %v", payload, err)
		}
	}
}
