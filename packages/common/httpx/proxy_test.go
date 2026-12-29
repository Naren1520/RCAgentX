package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	t.Cleanup(func() { _ = TrustProxies(nil) })

	request := func(remote string, xff ...string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = remote
		for _, v := range xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		return r
	}

	// No proxy configured: the header is never believed.
	_ = TrustProxies(nil)
	if got := ClientIP(request("203.0.113.9:4000", "1.2.3.4")); got != "203.0.113.9" {
		t.Fatalf("without trusted proxies want the peer, got %s", got)
	}

	if err := TrustProxies([]string{"172.28.0.0/16"}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remote string
		xff          []string
		want         string
	}{
		{"through our proxy", "172.28.0.2:5000", []string{"198.51.100.7"}, "198.51.100.7"},
		{"client forges an entry", "172.28.0.2:5000", []string{"1.1.1.1, 198.51.100.7"}, "198.51.100.7"},
		{"forged across two headers", "172.28.0.2:5000", []string{"1.1.1.1", "198.51.100.7"}, "198.51.100.7"},
		{"direct connection sends the header", "198.51.100.7:5000", []string{"1.1.1.1"}, "198.51.100.7"},
		{"proxy sends no header", "172.28.0.2:5000", nil, "172.28.0.2"},
		{"garbage header", "172.28.0.2:5000", []string{"not-an-ip"}, "172.28.0.2"},
	}
	for _, c := range cases {
		if got := ClientIP(request(c.remote, c.xff...)); got != c.want {
			t.Errorf("%s: want %s, got %s", c.name, c.want, got)
		}
	}

	if err := TrustProxies([]string{"nonsense"}); err == nil {
		t.Fatal("want an error for a bad network")
	}
}
