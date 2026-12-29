package billing

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
)

type Handler struct {
	svc             *Service
	paymentsEnabled bool
}

// NewHandler takes whether people can pay for plans here, so the website
// knows to offer it.
func NewHandler(svc *Service, paymentsEnabled bool) *Handler {
	return &Handler{svc: svc, paymentsEnabled: paymentsEnabled}
}

// PublicRoutes need no sign-in: the price list is public.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/plans", httpx.Wrap(h.plans))
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/account", httpx.Wrap(h.account))
}

func (h *Handler) plans(w http.ResponseWriter, r *http.Request) error {
	plans, err := h.svc.PublicPlans(r.Context())
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, map[string]any{"plans": plans})
	return nil
}

func (h *Handler) account(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	acct, err := h.svc.Account(r.Context(), user.ID.String())
	if err != nil {
		return err
	}
	plans, err := h.svc.PublicPlans(r.Context())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"plan":               acct.Plan,
		"usage":              acct.Usage,
		"voice_enabled":      acct.VoiceEnabled,
		"voice_seconds_left": acct.VoiceSecondsLeft(),
		"plan_ends_at":       acct.PlanEndsAt,
		"paid":               acct.Paid,
		"payments_enabled":   h.paymentsEnabled,
		"plans":              plans,
	})
	return nil
}
