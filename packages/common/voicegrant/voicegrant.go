// Package voicegrant issues and checks the short-lived credential that lets
// the voice agent reach one laptop on behalf of one user.
//
// The API signs a grant when a call starts; the relay verifies it. Both share
// VOICE_GRANT_SECRET. A grant names exactly one user and one device and
// expires on its own, so a leaked grant cannot reach other accounts, other
// laptops, or outlive the call.
package voicegrant

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Prefix marks a token as a voice grant rather than a Supabase access token.
const Prefix = "rcv_"

// MinSecretLen is the shortest signing secret accepted.
const MinSecretLen = 32

// Grant is what a voice agent is allowed to do.
type Grant struct {
	UserID    string `json:"sub"`
	DeviceID  string `json:"dev"`
	ExpiresAt int64  `json:"exp"` // unix seconds
}

var (
	ErrInvalid = errors.New("voicegrant: invalid grant")
	ErrExpired = errors.New("voicegrant: grant expired")
)

// Signer signs and verifies grants with HMAC-SHA256.
type Signer struct {
	secret []byte
}

// NewSigner rejects secrets too short to be safe.
func NewSigner(secret string) (*Signer, error) {
	if len(secret) < MinSecretLen {
		return nil, errors.New("voicegrant: VOICE_GRANT_SECRET must be at least 32 characters")
	}
	return &Signer{secret: []byte(secret)}, nil
}

func (s *Signer) mac(payload string) []byte {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte(payload))
	return m.Sum(nil)
}

// Sign returns a grant for userID and deviceID valid for ttl.
func (s *Signer) Sign(userID, deviceID string, ttl time.Duration) (string, error) {
	raw, err := json.Marshal(Grant{UserID: userID, DeviceID: deviceID, ExpiresAt: time.Now().Add(ttl).Unix()})
	if err != nil {
		return "", err
	}
	payload := base64.RawURLEncoding.EncodeToString(raw)
	return Prefix + payload + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload)), nil
}

// Verify checks the signature and expiry.
func (s *Signer) Verify(token string) (Grant, error) {
	var g Grant
	body, ok := strings.CutPrefix(token, Prefix)
	if !ok {
		return g, ErrInvalid
	}
	payload, sig, ok := strings.Cut(body, ".")
	if !ok {
		return g, ErrInvalid
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(payload)) {
		return g, ErrInvalid
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil || json.Unmarshal(raw, &g) != nil || g.UserID == "" || g.DeviceID == "" {
		return g, ErrInvalid
	}
	if time.Now().Unix() >= g.ExpiresAt {
		return g, ErrExpired
	}
	return g, nil
}
