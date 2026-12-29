package pairing

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
)

type Handler struct {
	svc          *Service
	claimLimiter *httpx.Limiter
}

// NewHandler takes a limiter keyed by user id that throttles code guessing.
func NewHandler(svc *Service, claimLimiter *httpx.Limiter) *Handler {
	return &Handler{svc: svc, claimLimiter: claimLimiter}
}

// PublicRoutes are called by the daemon before it has any credentials.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/pairing/start", httpx.Wrap(h.start))
	r.Post("/pairing/poll", httpx.Wrap(h.poll))
}

// UserRoutes require a signed-in user.
func (h *Handler) UserRoutes(r chi.Router) {
	r.Post("/pairing/lookup", httpx.Wrap(h.lookup))
	r.Post("/pairing/claim", httpx.Wrap(h.claim))
}

// lookup shares the claim limiter: both let a signed-in user test a code.
func (h *Handler) lookup(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.claimLimiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	res, err := h.svc.Lookup(r.Context(), body.Code)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		DeviceName string `json:"device_name"`
		Platform   string `json:"platform"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	res, err := h.svc.Start(r.Context(), body.DeviceName, body.Platform)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, res)
	return nil
}

func (h *Handler) poll(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		PollToken string `json:"poll_token"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	res, err := h.svc.Poll(r.Context(), body.PollToken)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}

func (h *Handler) claim(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	if !h.claimLimiter.Allow(user.ID.String()) {
		return apperr.TooManyRequests()
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	res, err := h.svc.Claim(r.Context(), user.ID.String(), body.Code)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, res)
	return nil
}
