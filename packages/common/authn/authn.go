// Package authn verifies Supabase Auth access tokens.
//
// Supabase signs access tokens with an asymmetric key published at the
// project's JWKS endpoint. Older projects and the local CLI stack may still
// sign with a shared HS256 secret, so that is supported when a secret is set.
package authn

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/httpx"
)

// User is the authenticated caller.
type User struct {
	ID        uuid.UUID
	Email     string
	ExpiresAt time.Time // when the access token stops being valid

	// DeviceScope, when set, limits this caller to one device. It is set for
	// the voice agent, which acts for a user on a single laptop.
	DeviceScope string
}

type claims struct {
	Email string `json:"email"`
	jwt.RegisteredClaims
}

// Verifier validates access tokens for one Supabase project.
type Verifier struct {
	parser  *jwt.Parser
	keyfunc jwt.Keyfunc
}

// Config selects how tokens are verified.
type Config struct {
	SupabaseURL string // e.g. https://abc.supabase.co
	JWTSecret   string // optional: legacy HS256 secret
}

// NewVerifier builds a Verifier. With no JWTSecret it fetches and keeps
// refreshing the project's JWKS until ctx is cancelled.
func NewVerifier(ctx context.Context, cfg Config) (*Verifier, error) {
	base := strings.TrimRight(cfg.SupabaseURL, "/")
	if base == "" {
		return nil, errors.New("authn: supabase url is required")
	}
	opts := []jwt.ParserOption{
		jwt.WithIssuer(base + "/auth/v1"),
		jwt.WithAudience("authenticated"),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(30 * time.Second), // clock skew
	}

	v := &Verifier{}
	if cfg.JWTSecret != "" {
		secret := []byte(cfg.JWTSecret)
		v.keyfunc = func(*jwt.Token) (any, error) { return secret, nil }
		opts = append(opts, jwt.WithValidMethods([]string{"HS256"}))
	} else {
		jwks, err := keyfunc.NewDefaultCtx(ctx, []string{base + "/auth/v1/.well-known/jwks.json"})
		if err != nil {
			return nil, fmt.Errorf("authn: load jwks: %w", err)
		}
		v.keyfunc = jwks.Keyfunc
		// Asymmetric only: never let a token choose HS256 against a public key.
		opts = append(opts, jwt.WithValidMethods([]string{"ES256", "RS256", "EdDSA"}))
	}
	v.parser = jwt.NewParser(opts...)
	return v, nil
}

// Verify checks signature, issuer, audience and expiry and returns the user.
func (v *Verifier) Verify(token string) (User, error) {
	var c claims
	if _, err := v.parser.ParseWithClaims(token, &c, v.keyfunc); err != nil {
		return User{}, apperr.Unauthorized("Your session is invalid or has expired. Sign in again.").Wrap(err)
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return User{}, apperr.Unauthorized("Your session is invalid or has expired. Sign in again.").Wrap(err)
	}
	return User{ID: id, Email: c.Email, ExpiresAt: c.ExpiresAt.Time}, nil
}

type ctxKey struct{}

// Middleware requires a valid bearer token and stores the user in the context.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := BearerToken(r)
		if !ok {
			httpx.Error(w, r, apperr.Unauthorized("Sign in to continue."))
			return
		}
		user, err := v.Verify(token)
		if err != nil {
			httpx.Error(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, user)))
	})
}

// UserFrom returns the user stored by Middleware.
func UserFrom(ctx context.Context) (User, error) {
	u, ok := ctx.Value(ctxKey{}).(User)
	if !ok {
		return User{}, apperr.Unauthorized("Sign in to continue.")
	}
	return u, nil
}

// BearerToken extracts the token from an Authorization header.
func BearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}
