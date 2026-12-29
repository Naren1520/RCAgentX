// Package httpx holds the HTTP plumbing shared by the services: JSON
// responses, strict request decoding and the middleware stack.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"rcagentx/packages/common/apperr"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

// JSON writes v with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}

// Error writes err as a JSON error body. Server-side failures are logged with
// their cause; the client only ever sees the code, message and request id.
func Error(w http.ResponseWriter, r *http.Request, err error) {
	e := apperr.From(err)
	reqID := RequestIDFrom(r.Context())
	if e.Status >= 500 {
		slog.ErrorContext(r.Context(), "request failed",
			"request_id", reqID, "method", r.Method, "path", r.URL.Path, "err", e.Error())
	}
	JSON(w, e.Status, errorBody{Error: errorDetail{Code: e.Code, Message: e.Message, RequestID: reqID}})
}

// Decode reads a JSON body into dst. It rejects unknown fields, trailing data
// and bodies over the limit set by the BodyLimit middleware.
func Decode(r *http.Request, dst any) error {
	if r.Body == nil {
		return apperr.Invalid("Request body is required.")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.As(err, &maxErr):
			return apperr.New(http.StatusRequestEntityTooLarge, "body_too_large", "Request body is too large.")
		case errors.Is(err, io.EOF):
			return apperr.Invalid("Request body is required.")
		default:
			return apperr.Invalid("Request body is not valid JSON for this endpoint.")
		}
	}
	if dec.More() {
		return apperr.Invalid("Request body must contain a single JSON object.")
	}
	return nil
}

// Handler is an http handler that returns an error instead of writing one.
type Handler func(w http.ResponseWriter, r *http.Request) error

// Wrap adapts a Handler so every returned error goes through Error.
func Wrap(h Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := h(w, r); err != nil {
			Error(w, r, err)
		}
	}
}
