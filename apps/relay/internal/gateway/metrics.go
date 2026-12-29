package gateway

import (
	"github.com/prometheus/client_golang/prometheus"

	"rcagentx/packages/common/observe"
)

var relayed = observe.Counter("rcagentx_relay_messages_total", "Messages passed along by the relay.", "direction")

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
}
