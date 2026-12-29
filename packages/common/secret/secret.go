// Package secret generates and hashes the random credentials used for device
// tokens and pairing. Tokens are 256 bits from crypto/rand, so a plain SHA-256
// is the right hash: there is nothing to brute force, unlike a password.
package secret

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

const (
	DeviceTokenPrefix = "rcd_"
	PollTokenPrefix   = "rcp_"
)

// NewToken returns prefix + 32 random bytes, base64url encoded.
func NewToken(prefix string) (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("secret: read random: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// Hash returns the SHA-256 of a token, which is what gets stored.
func Hash(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// codeAlphabet leaves out characters that are easy to confuse when read off a
// screen or said aloud (0/O, 1/I/L).
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// NewPairingCode returns an 8 character code such as "K7QM2XPD".
func NewPairingCode() (string, error) {
	const n = 8
	out := make([]byte, n)
	buf := make([]byte, 1)
	// Rejection sampling keeps the distribution uniform.
	max := byte(256 - 256%len(codeAlphabet))
	for i := 0; i < n; {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("secret: read random: %w", err)
		}
		if buf[0] >= max {
			continue
		}
		out[i] = codeAlphabet[int(buf[0])%len(codeAlphabet)]
		i++
	}
	return string(out), nil
}

// NormalizeCode upper-cases a typed code and drops spaces and dashes.
func NormalizeCode(s string) string {
	s = strings.ToUpper(s)
	s = strings.NewReplacer(" ", "", "-", "").Replace(s)
	return s
}
