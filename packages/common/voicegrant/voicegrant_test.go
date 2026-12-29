package voicegrant

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const secret = "0123456789abcdef0123456789abcdef"

func TestSignAndVerify(t *testing.T) {
	s, err := NewSigner(secret)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.Sign("user-1", "dev-1", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.Verify(tok)
	if err != nil || g.UserID != "user-1" || g.DeviceID != "dev-1" {
		t.Fatalf("verify = %+v, %v", g, err)
	}

	// Changing the payload breaks the signature.
	payload, sig, _ := strings.Cut(strings.TrimPrefix(tok, Prefix), ".")
	other, _ := s.Sign("user-2", "dev-1", time.Minute)
	otherPayload, _, _ := strings.Cut(strings.TrimPrefix(other, Prefix), ".")
	if _, err := s.Verify(Prefix + otherPayload + "." + sig); !errors.Is(err, ErrInvalid) {
		t.Fatalf("swapped payload: want ErrInvalid, got %v", err)
	}
	_ = payload

	// A different secret does not verify.
	s2, _ := NewSigner(strings.Repeat("z", 32))
	if _, err := s2.Verify(tok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("wrong secret: want ErrInvalid, got %v", err)
	}

	expired, _ := s.Sign("user-1", "dev-1", -time.Second)
	if _, err := s.Verify(expired); !errors.Is(err, ErrExpired) {
		t.Fatalf("want ErrExpired, got %v", err)
	}

	for _, bad := range []string{"", "rcv_", "rcv_abc", "rcv_a.b", "eyJhbGciOi.x.y"} {
		if _, err := s.Verify(bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: want ErrInvalid, got %v", bad, err)
		}
	}
}

func TestShortSecretRejected(t *testing.T) {
	if _, err := NewSigner("too-short"); err == nil {
		t.Fatal("want error for short secret")
	}
}
