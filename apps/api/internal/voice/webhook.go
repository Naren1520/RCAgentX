package voice

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
)

// webhookEvent is the part of a LiveKit event this service uses.
type webhookEvent struct {
	Event string `json:"event"`
	Room  struct {
		Name string `json:"name"`
	} `json:"room"`
}

// readWebhook checks that an event really comes from the voice server and
// returns it. LiveKit signs each event with a short-lived token, made with the
// API secret, that carries the SHA-256 of the body: a forged or altered event
// fails either the signature or the hash.
func readWebhook(r *http.Request, apiKey, apiSecret string) (webhookEvent, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return webhookEvent{}, err
	}
	raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if raw == "" {
		return webhookEvent{}, errors.New("no signature")
	}

	var claims struct {
		jwt.RegisteredClaims
		Sha256 string `json:"sha256"`
	}
	_, err = jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return []byte(apiSecret), nil },
		jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(apiKey), jwt.WithExpirationRequired())
	if err != nil {
		return webhookEvent{}, err
	}
	sum := sha256.Sum256(body)
	if subtle.ConstantTimeCompare([]byte(claims.Sha256), []byte(base64.StdEncoding.EncodeToString(sum[:]))) != 1 {
		return webhookEvent{}, errors.New("body does not match its signature")
	}

	var event webhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		return webhookEvent{}, err
	}
	return event, nil
}
