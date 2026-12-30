package invoices

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/page"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/billing/invoices", httpx.Wrap(h.list))
	r.Get("/billing/invoices/{id}", httpx.Wrap(h.get))
	r.Get("/billing/profile", httpx.Wrap(h.profile))
	r.Put("/billing/profile", httpx.Wrap(h.saveProfile))
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	req, err := page.Parse(r, 20, 100)
	if err != nil {
		return err
	}
	invoices, next, err := h.svc.List(r.Context(), user.ID.String(), req)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"invoices": invoices, "next_cursor": next})
	return nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	invoice, err := h.svc.Get(r.Context(), user.ID.String(), chi.URLParam(r, "id"))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, invoice)
	return nil
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	p, err := h.svc.Profile(r.Context(), user.ID.String())
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}

func (h *Handler) saveProfile(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	var body Profile
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	p, err := h.svc.SaveProfile(r.Context(), user.ID.String(), body)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, p)
	return nil
}
