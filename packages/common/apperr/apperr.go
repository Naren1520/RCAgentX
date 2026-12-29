// Package apperr defines the error type every service returns across its
// boundary. An Error carries a stable machine code, an HTTP status and a
// message that is safe to show to a client; the wrapped cause is only logged.
package apperr

import (
	"errors"
	"fmt"
	"net/http"
)

// Error is an application error that is safe to serialise to a client.
type Error struct {
	Code    string // stable, snake_case; clients branch on this
	Status  int    // HTTP status
	Message string // human readable, never contains internals
	cause   error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// Wrap attaches an internal cause without changing what the client sees.
func (e *Error) Wrap(cause error) *Error {
	c := *e
	c.cause = cause
	return &c
}

func New(status int, code, message string) *Error {
	return &Error{Code: code, Status: status, Message: message}
}

func Invalid(message string) *Error {
	return New(http.StatusBadRequest, "invalid_request", message)
}

func Unauthorized(message string) *Error {
	return New(http.StatusUnauthorized, "unauthorized", message)
}

func Forbidden(message string) *Error {
	return New(http.StatusForbidden, "forbidden", message)
}

func NotFound(message string) *Error {
	return New(http.StatusNotFound, "not_found", message)
}

func Conflict(message string) *Error {
	return New(http.StatusConflict, "conflict", message)
}

func Gone(message string) *Error {
	return New(http.StatusGone, "expired", message)
}

func TooManyRequests() *Error {
	return New(http.StatusTooManyRequests, "rate_limited", "Too many requests. Wait a moment and try again.")
}

// Internal hides the cause behind a generic message.
func Internal(cause error) *Error {
	return New(http.StatusInternalServerError, "internal", "Something went wrong on our side.").Wrap(cause)
}

// From converts any error into an *Error. Unknown errors become Internal so
// that nothing unexpected is ever echoed to a client.
func From(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return Internal(err)
}
