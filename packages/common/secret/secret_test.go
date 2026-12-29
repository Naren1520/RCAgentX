package secret

import (
	"strings"
	"testing"
)

func TestPairingCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		code, err := NewPairingCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != 8 || strings.Trim(code, codeAlphabet) != "" {
			t.Fatalf("bad code %q", code)
		}
		seen[code] = true
	}
	if len(seen) < 499 {
		t.Fatalf("codes are not random enough: %d unique of 500", len(seen))
	}
	if got := NormalizeCode(" k7qm-2xpd "); got != "K7QM2XPD" {
		t.Fatalf("NormalizeCode = %q", got)
	}
}

func TestTokens(t *testing.T) {
	a, _ := NewToken(DeviceTokenPrefix)
	b, _ := NewToken(DeviceTokenPrefix)
	if a == b || !strings.HasPrefix(a, DeviceTokenPrefix) || len(a) < 40 {
		t.Fatalf("bad tokens %q %q", a, b)
	}
	if string(Hash(a)) == string(Hash(b)) || len(Hash(a)) != 32 {
		t.Fatal("hash should be 32 bytes and differ per token")
	}
}
