package support

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/authn"
	"rcagentx/packages/common/httpx"
)

// Handler is the HTTP layer for the support chat. Every route is public.
type Handler struct {
	svc      *Service
	verifier *authn.Verifier
	starts   *httpx.Limiter // new chats per address
	sends    *httpx.Limiter // messages per address
}

func NewHandler(svc *Service, verifier *authn.Verifier, starts, sends *httpx.Limiter) *Handler {
	return &Handler{svc: svc, verifier: verifier, starts: starts, sends: sends}
}

func (h *Handler) Routes(r chi.Router) {
	r.Get("/support", httpx.Wrap(h.status))
	r.Post("/support/chats", httpx.Wrap(h.start))
	r.Get("/support/chat", httpx.Wrap(h.open))
	r.Delete("/support/chat", httpx.Wrap(h.remove))
	r.Post("/support/chat/messages", httpx.Wrap(h.send))
}

// chatToken reads "Authorization: Support <key>". The key is a secret, so it
// travels in a header and never in the address.
func chatToken(r *http.Request) string {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Support") {
		return ""
	}
	return strings.TrimSpace(token)
}

func (h *Handler) status(w http.ResponseWriter, _ *http.Request) error {
	httpx.JSON(w, http.StatusOK, map[string]any{"enabled": h.svc.Enabled()})
	return nil
}

func (h *Handler) start(w http.ResponseWriter, r *http.Request) error {
	if !h.starts.Allow(httpx.ClientIP(r)) {
		return apperr.TooManyRequests()
	}
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	// Signing in is optional here. A sign-in that does not check out is
	// ignored, not an error: the visitor simply counts as not signed in.
	var signedIn *authn.User
	if token, ok := authn.BearerToken(r); ok {
		if user, err := h.verifier.Verify(token); err == nil && user.DeviceScope == "" {
			signedIn = &user
		}
	}
	token, chat, messages, err := h.svc.Start(r.Context(), body.Name, body.Email, signedIn)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"token": token, "chat": chat, "messages": messages})
	return nil
}

func (h *Handler) open(w http.ResponseWriter, r *http.Request) error {
	chat, messages, err := h.svc.Open(r.Context(), chatToken(r))
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"chat": chat, "messages": messages})
	return nil
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) error {
	if err := h.svc.Delete(r.Context(), chatToken(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (h *Handler) send(w http.ResponseWriter, r *http.Request) error {
	if !h.sends.Allow(httpx.ClientIP(r)) {
		return apperr.TooManyRequests()
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := httpx.Decode(r, &body); err != nil {
		return err
	}
	asked, replied, err := h.svc.Send(r.Context(), chatToken(r), body.Text)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"messages": []Message{asked, replied}})
	return nil
}
