package payments

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
)

type Handler struct {
	svc     *Service
	limiter *httpx.Limiter // per person: starting a payment calls Razorpay
}

func NewHandler(svc *Service, limiter *httpx.Limiter) *Handler {
	return &Handler{svc: svc, limiter: limiter}
}

func (h *Handler) Routes(r chi.Router) {
	r.Post("/billing/checkout", httpx.Wrap(h.start))
	r.Post("/billing/confirm", httpx.Wrap(h.confirm))
	r.Post("/billing/cancel", httpx.Wrap(h.cancel))
}

// WebhookRoutes receive events from Razorpay. There is no sign-in: each
// request is signed with the webhook secret.
func (h *Handler) WebhookRoutes(r chi.Router) {
	r.Post("/billing/webhook", httpx.Wrap(h.webhook))
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.limiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	var body struct {
		PlanID string `json:"plan_id"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	checkout, err := h.svc.Start(r.Context(), user.ID.String(), body.PlanID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, checkout)
	return nil
}

func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.limiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	var body struct {
		PaymentID      string `json:"razorpay_payment_id"`
		SubscriptionID string `json:"razorpay_subscription_id"`
		Signature      string `json:"razorpay_signature"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	active, err := h.svc.Confirm(r.Context(), user.ID.String(), body.PaymentID, body.SubscriptionID, body.Signature)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"active": active})
	return nil
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.limiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	if err := h.svc.Cancel(r.Context(), user.ID.String()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) error {
	// The signature covers the exact bytes sent, so read them untouched.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return apperr.New(http.StatusRequestEntityTooLarge, "too_large", "The event is too large.")
	}
	if err := h.svc.Event(r.Context(), r.Header.Get("X-Razorpay-Event-Id"), body, r.Header.Get("X-Razorpay-Signature")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
