// Package payments lets people pay for a plan through Razorpay and keeps
// their subscription here in step with Razorpay's.
package payments

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"rcagentx/packages/common/breaker"
	"rcagentx/packages/common/observe"
)

// Config holds the Razorpay keys. They come from the environment only.
type Config struct {
	KeyID         string // public: the browser needs it to open checkout
	KeySecret     string
	WebhookSecret string
	// BaseURL is Razorpay's API. Tests point it at a stand-in.
	BaseURL string
}

// Enabled reports whether paying for plans is set up.
func (c Config) Enabled() bool {
	return c.KeyID != "" && c.KeySecret != "" && c.WebhookSecret != ""
}

// Subscription statuses at Razorpay.
const (
	rzCreated       = "created"
	rzAuthenticated = "authenticated"
	rzActive        = "active"
	rzPending       = "pending"
	rzHalted        = "halted"
	rzPaused        = "paused"
	rzCancelled     = "cancelled"
	rzCompleted     = "completed"
	rzExpired       = "expired"
)

// Subscription is the part of a Razorpay subscription this service uses.
// Times are Unix seconds; zero means not set.
type Subscription struct {
	ID           string            `json:"id"`
	PlanID       string            `json:"plan_id"`
	Status       string            `json:"status"`
	CurrentStart int64             `json:"current_start"`
	CurrentEnd   int64             `json:"current_end"`
	EndedAt      int64             `json:"ended_at"`
	PaidCount    int               `json:"paid_count"`
	Notes        map[string]string `json:"-"`
	RawNotes     json.RawMessage   `json:"notes"`
}

// notes reads the notes, which Razorpay sends as an object, or as an empty
// array when there are none.
func (s *Subscription) notes() map[string]string {
	if s.Notes == nil {
		s.Notes = map[string]string{}
		_ = json.Unmarshal(s.RawNotes, &s.Notes)
	}
	return s.Notes
}

// Gateway is what the service needs from Razorpay.
type Gateway interface {
	CreatePlan(ctx context.Context, name, description string, amountMinor int, currency string) (string, error)
	CreateSubscription(ctx context.Context, planID string, notes map[string]string) (Subscription, error)
	GetSubscription(ctx context.Context, id string) (Subscription, error)
	GetPayment(ctx context.Context, id string) (Payment, error)
	// CancelSubscription stops a subscription now, or at the end of the paid
	// period. Cancelling one that has already ended is not an error.
	CancelSubscription(ctx context.Context, id string, atPeriodEnd bool) error
}

// Client talks to Razorpay's API.
type Client struct {
	cfg     Config
	http    *http.Client
	breaker *breaker.Breaker
}

func NewClient(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.razorpay.com"
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 15 * time.Second, Transport: observe.TracedTransport(nil)},
		// Razorpay refusing a request (a 4xx) is an answer, not an outage.
		breaker: breaker.New("razorpay", breaker.Options{Threshold: 5, Cooldown: 30 * time.Second, IsFailure: outage, OnChange: observe.BreakerChanged}),
	}
}

// outage reports whether err means Razorpay itself is unhealthy.
func outage(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}
	var refused *apiError
	if errors.As(err, &refused) {
		return refused.Status >= 500 || refused.Status == http.StatusTooManyRequests
	}
	return true
}

// do makes one call unless Razorpay has been failing, in which case it fails
// at once instead of making the person wait for another timeout.
func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	err := c.breaker.Do(ctx, func(ctx context.Context) error { return c.call(ctx, method, path, body, out) })
	if errors.Is(err, breaker.ErrOpen) {
		return fmt.Errorf("reach razorpay: %w", err)
	}
	return err
}

// apiError is Razorpay refusing a request. Its text is for our logs, never
// for the person.
type apiError struct {
	Status      int
	Code        string
	Description string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("razorpay answered %d %s: %s", e.Status, e.Code, e.Description)
}

func (c *Client) call(ctx context.Context, method, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.cfg.KeyID, c.cfg.KeySecret)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// The default error text includes the URL but never the keys.
		return fmt.Errorf("reach razorpay: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read razorpay's answer: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var failure struct {
			Error struct {
				Code        string `json:"code"`
				Description string `json:"description"`
			} `json:"error"`
		}
		_ = json.Unmarshal(raw, &failure)
		return &apiError{Status: resp.StatusCode, Code: failure.Error.Code, Description: failure.Error.Description}
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (c *Client) CreatePlan(ctx context.Context, name, description string, amountMinor int, currency string) (string, error) {
	item := map[string]any{"name": name, "amount": amountMinor, "currency": currency}
	if description != "" {
		item["description"] = description
	}
	var out struct {
		ID string `json:"id"`
	}
	err := c.do(ctx, http.MethodPost, "/v1/plans", map[string]any{"period": "monthly", "interval": 1, "item": item}, &out)
	if err == nil && out.ID == "" {
		err = errors.New("razorpay returned a plan without an id")
	}
	return out.ID, err
}

// billingCycles is how many monthly charges a subscription is created for.
// Razorpay needs a number; this is ten years, after which the person would
// subscribe again.
const billingCycles = 120

func (c *Client) CreateSubscription(ctx context.Context, planID string, notes map[string]string) (Subscription, error) {
	var out Subscription
	err := c.do(ctx, http.MethodPost, "/v1/subscriptions", map[string]any{
		"plan_id": planID, "total_count": billingCycles, "quantity": 1, "customer_notify": true, "notes": notes,
		// An abandoned checkout stops being payable after an hour.
		"expire_by": time.Now().Add(time.Hour).Unix(),
	}, &out)
	if err == nil && out.ID == "" {
		err = errors.New("razorpay returned a subscription without an id")
	}
	return out, err
}

func (c *Client) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	var out Subscription
	err := c.do(ctx, http.MethodGet, "/v1/subscriptions/"+url.PathEscape(id), nil, &out)
	return out, err
}

// Payment is one charge at Razorpay.
type Payment struct {
	ID        string `json:"id"`
	Amount    int    `json:"amount"` // in the currency's smallest unit
	Currency  string `json:"currency"`
	Status    string `json:"status"`
	CreatedAt int64  `json:"created_at"`
}

// Captured reports whether the money was actually taken.
func (p Payment) Captured() bool { return p.Status == "captured" }

func (c *Client) GetPayment(ctx context.Context, id string) (Payment, error) {
	var out Payment
	err := c.do(ctx, http.MethodGet, "/v1/payments/"+url.PathEscape(id), nil, &out)
	return out, err
}

func (c *Client) CancelSubscription(ctx context.Context, id string, atPeriodEnd bool) error {
	err := c.do(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id)+"/cancel",
		map[string]any{"cancel_at_cycle_end": atPeriodEnd}, nil)
	var refused *apiError
	if !errors.As(err, &refused) || refused.Status != http.StatusBadRequest {
		return err
	}
	// Razorpay refuses to cancel what is not running. If it has in fact
	// ended, or was never paid for, there is nothing left to cancel.
	sub, getErr := c.GetSubscription(ctx, id)
	if getErr != nil {
		return err
	}
	switch sub.Status {
	case rzCancelled, rzCompleted, rzExpired:
		return nil
	case rzCreated:
		if atPeriodEnd {
			return nil
		}
	case rzAuthenticated, rzPending, rzHalted, rzPaused:
		if atPeriodEnd {
			// These cannot be cancelled "at period end"; stop them now.
			return c.do(ctx, http.MethodPost, "/v1/subscriptions/"+url.PathEscape(id)+"/cancel",
				map[string]any{"cancel_at_cycle_end": false}, nil)
		}
	}
	return err
}

func sign(secret string, message []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(message)
	return hex.EncodeToString(mac.Sum(nil))
}

// validCheckout reports whether Razorpay's checkout really completed for this
// payment and subscription: it signs the two ids with our key secret.
func validCheckout(keySecret, paymentID, subscriptionID, signature string) bool {
	want := sign(keySecret, []byte(paymentID+"|"+subscriptionID))
	return hmac.Equal([]byte(want), []byte(signature))
}

// validWebhook reports whether an event really comes from Razorpay: it signs
// the exact bytes of the body with the webhook secret.
func validWebhook(webhookSecret string, body []byte, signature string) bool {
	return signature != "" && hmac.Equal([]byte(sign(webhookSecret, body)), []byte(signature))
}
