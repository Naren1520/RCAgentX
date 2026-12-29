package httpx

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"time"
)

// trustedProxies holds the networks whose X-Forwarded-For header is believed.
var trustedProxies atomic.Pointer[[]netip.Prefix]

// TrustProxies names the networks our own reverse proxy connects from, as
// CIDRs ("172.28.0.0/16"). Only requests arriving from those networks have
// their X-Forwarded-For header honoured. With none set the header is always
// ignored, which is right when clients connect directly.
func TrustProxies(cidrs []string) error {
	prefixes := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		p, err := netip.ParsePrefix(strings.TrimSpace(c))
		if err != nil {
			return fmt.Errorf("TRUSTED_PROXIES: %q is not a network like 10.0.0.0/8", c)
		}
		prefixes = append(prefixes, p.Masked())
	}
	trustedProxies.Store(&prefixes)
	return nil
}

func isTrusted(addr netip.Addr) bool {
	list := trustedProxies.Load()
	if list == nil {
		return false
	}
	addr = addr.Unmap()
	for _, p := range *list {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// ClientIP returns the address of the client, for rate limiting.
//
// X-Forwarded-For is written by whoever sends the request, so it is believed
// only when the connection comes from a trusted proxy. Then the client is the
// right-most entry that is not itself a trusted proxy: entries further left
// were supplied by the client and can be forged.
func ClientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil || !isTrusted(peer) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		if !isTrusted(addr) {
			return addr.Unmap().String()
		}
	}
	return host
}

// Healthcheck asks the server on addr (":8080") whether it is healthy. It is
// what `<binary> healthcheck` runs inside a container, where there is no curl.
func Healthcheck(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("healthcheck: bad address %q", addr)
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck: status %d", resp.StatusCode)
	}
	return nil
}
