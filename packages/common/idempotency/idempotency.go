// Package idempotency makes a request safe to send twice.
//
// A client that is not sure a request arrived (the connection dropped, the
// phone lost signal) sends it again with the same Idempotency-Key header. The
// first request does the work and its answer is kept; a repeat gets that same
// answer back without the work being done a second time.
//
// Keys belong to one caller (the scope) and are kept for 24 hours.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"rcagentx/packages/common/apperr"
)

// Header is the request header carrying the key.
const Header = "Idempotency-Key"

// ReplayedHeader marks an answer that was kept from an earlier request.
const ReplayedHeader = "Idempotency-Replayed"

// maxStoredBody is the largest answer worth keeping. A bigger one is sent
// normally and the key is released, so a repeat simply runs again.
const maxStoredBody = 256 << 10

var (
	// ErrInProgress means the first request with this key has not finished.
	ErrInProgress = errors.New("idempotency: request in progress")
	// ErrMismatch means the key was already used for a different request.
	ErrMismatch = errors.New("idempotency: key reused for a different request")
)

// Record is a kept answer.
type Record struct {
	Status      int
	ContentType string
	Body        []byte
}

// Store remembers keys. Implementations are safe for concurrent use.
type Store interface {
	// Begin claims key for scope. It returns (nil, nil) when this caller now
	// owns the key and must do the work, the kept Record when the work was
	// already done, ErrInProgress or ErrMismatch.
	Begin(ctx context.Context, scope, key, fingerprint string) (*Record, error)
	// Finish keeps the answer for repeats.
	Finish(ctx context.Context, scope, key string, rec Record) error
	// Abandon releases the key so the request can be tried again.
	Abandon(ctx context.Context, scope, key string) error
}

func validKey(k string) bool {
	if len(k) < 8 || len(k) > 128 {
		return false
	}
	for _, c := range k {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func writeError(w http.ResponseWriter, r *http.Request, onError func(http.ResponseWriter, *http.Request, error), err error) {
	onError(w, r, err)
}

// Middleware applies idempotency to requests that change something and carry
// the header. Requests without the header pass straight through, so the
// header is always optional. scope names the caller (the signed-in user);
// when it returns "" the request is not covered. onError writes an error in
// the service's own format.
func Middleware(store Store, scope func(*http.Request) string, onError func(http.ResponseWriter, *http.Request, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get(Header)
			if key == "" || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			if !validKey(key) {
				writeError(w, r, onError, apperr.Invalid("Idempotency-Key must be 8 to 128 letters, digits, hyphens or underscores."))
				return
			}
			who := scope(r)
			if who == "" {
				next.ServeHTTP(w, r)
				return
			}

			// The body is part of what makes two requests "the same".
			var body []byte
			if r.Body != nil {
				var err error
				if body, err = io.ReadAll(r.Body); err != nil {
					var tooBig *http.MaxBytesError
					if errors.As(err, &tooBig) {
						writeError(w, r, onError, apperr.New(http.StatusRequestEntityTooLarge, "body_too_large", "Request body is too large."))
						return
					}
					writeError(w, r, onError, apperr.Invalid("The request body could not be read."))
					return
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			sum := sha256.New()
			sum.Write([]byte(r.Method + " " + r.URL.Path + "\n"))
			sum.Write(body)
			fingerprint := hex.EncodeToString(sum.Sum(nil))

			rec, err := store.Begin(r.Context(), who, key, fingerprint)
			switch {
			case errors.Is(err, ErrInProgress):
				w.Header().Set("Retry-After", "2")
				writeError(w, r, onError, apperr.New(http.StatusConflict, "request_in_progress", "This request is still being handled. Wait a moment and try again."))
				return
			case errors.Is(err, ErrMismatch):
				writeError(w, r, onError, apperr.New(http.StatusUnprocessableEntity, "idempotency_key_reused", "This Idempotency-Key was already used for a different request."))
				return
			case err != nil:
				// The store is down. Doing the work once is still better than
				// refusing it, so carry on without the guarantee.
				slog.ErrorContext(r.Context(), "idempotency store unavailable; handling request without it", "err", err)
				next.ServeHTTP(w, r)
				return
			case rec != nil:
				if rec.ContentType != "" {
					w.Header().Set("Content-Type", rec.ContentType)
				}
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set(ReplayedHeader, "true")
				w.WriteHeader(rec.Status)
				_, _ = w.Write(rec.Body)
				return
			}

			cw := &capture{ResponseWriter: w, status: http.StatusOK}
			finished := false
			// Released on a panic or a dropped connection, so a retry can run.
			defer func() {
				if !finished {
					release(r.Context(), store, who, key)
				}
			}()
			next.ServeHTTP(cw, r)
			finished = true

			// A server error or an oversized answer is not kept: the repeat
			// should get a fresh attempt, not the same failure for a day.
			if cw.status >= 500 || cw.overflow {
				release(r.Context(), store, who, key)
				return
			}
			// The client may have gone; the answer is still worth keeping.
			ctx := context.WithoutCancel(r.Context())
			if err := store.Finish(ctx, who, key, Record{Status: cw.status, ContentType: w.Header().Get("Content-Type"), Body: cw.buf.Bytes()}); err != nil {
				slog.ErrorContext(ctx, "idempotency: could not keep the answer", "err", err)
				release(ctx, store, who, key)
			}
		})
	}
}

func release(ctx context.Context, store Store, scope, key string) {
	if err := store.Abandon(context.WithoutCancel(ctx), scope, key); err != nil {
		slog.ErrorContext(ctx, "idempotency: could not release the key", "err", err)
	}
}

// capture copies what the handler writes while passing it on.
type capture struct {
	http.ResponseWriter
	status   int
	buf      bytes.Buffer
	overflow bool
}

func (c *capture) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func (c *capture) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}

func (c *capture) Write(p []byte) (int, error) {
	if !c.overflow {
		if c.buf.Len()+len(p) > maxStoredBody {
			c.overflow = true
			c.buf.Reset()
		} else {
			c.buf.Write(p)
		}
	}
	return c.ResponseWriter.Write(p)
}
