package devices

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
	"rcagentx/packages/common/page"
)

// Handler is the HTTP layer for devices. Routes need a signed-in user, apart
// from SelfRoutes, which a laptop calls with its device token.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Routes(r chi.Router) {
	r.Get("/devices", httpx.Wrap(h.list))
	r.Patch("/devices/{id}", httpx.Wrap(h.rename))
	r.Delete("/devices/{id}", httpx.Wrap(h.revoke))
}

// SelfRoutes are called by a laptop with its own device token, not by a user.
func (h *Handler) SelfRoutes(r chi.Router) {
	r.Delete("/device", httpx.Wrap(h.revokeSelf))
}

func (h *Handler) revokeSelf(w http.ResponseWriter, r *http.Request) error {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return apperr.Unauthorized("A device token is required.")
	}
	if err := h.svc.RevokeSelf(r.Context(), strings.TrimSpace(token)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func deviceID(r *http.Request) (string, error) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		return "", apperr.NotFound("That device does not exist.")
	}
	return id.String(), nil
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	req, err := page.Parse(r, 50, 100)
	if err != nil {
		return err
	}
	list, next, err := h.svc.List(r.Context(), user.ID.String(), req)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"devices": list, "next_cursor": next})
	return nil
}

func (h *Handler) rename(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	id, err := deviceID(r)
	if err != nil {
		return err
	}
	var body struct {
		Name string `json:"name"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	d, err := h.svc.Rename(r.Context(), user.ID.String(), id, body.Name)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, d)
	return nil
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) error {
	user, err := authn.UserFrom(r.Context())
	if err != nil {
		return err
	}
	id, err := deviceID(r)
	if err != nil {
		return err
	}
	if err := h.svc.Revoke(r.Context(), user.ID.String(), id); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
