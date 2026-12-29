package gateway

import (
	"github.com/prometheus/client_golang/prometheus"

	"rcagentx/packages/common/observe"
)

var (
	relayed = observe.Counter("rcagentx_relay_messages_total", "Messages passed along by the relay.", "direction")
	// op is to_device, to_browser, presence or takeover.
	busFailures = observe.Counter("rcagentx_relay_bus_failures_total", "Messages and presence updates that could not reach other relay copies.", "op")
)

// RegisterMetrics exposes the hub's live connection counts.
func RegisterMetrics(h *Hub) {
	const name, help = "rcagentx_relay_connections", "Open relay connections."
	observe.Gauge(name, help, prometheus.Labels{"kind": "device"}, func() float64 {
		devices, _ := h.Counts()
		return float64(devices)
	})
	observe.Gauge(name, help, prometheus.Labels{"kind": "browser"}, func() float64 {
		_, browsers := h.Counts()
		return float64(browsers)
	})
	observe.Gauge("rcagentx_relay_bus_up", "1 when other relay copies can be reached, 0 when the shared bus is down.", nil, func() float64 {
		if _, healthy := h.BusStatus(); healthy {
			return 1
		}
		return 0
	})
}
