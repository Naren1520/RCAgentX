package observe

import (
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"rcagentx/packages/common/breaker"
)

var (
	breakerChanges = Counter("rcagentx_breaker_state_changes_total",
		"Times a circuit breaker around an outside service changed state.", "service", "to")
	jobAttempts = Counter("rcagentx_job_attempts_total",
		"Background job attempts by how they ended: done, retry or dead.", "kind", "outcome")
	jobSeconds = register(prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "rcagentx_job_duration_seconds",
		Help:    "How long background job attempts took.",
		Buckets: []float64{0.05, 0.25, 1, 5, 15, 60},
	}, []string{"kind"}))
)

// BreakerChanged is a breaker's OnChange: it logs and counts the change. An
// opening circuit is logged as an error so it reaches error reporting.
func BreakerChanged(name string, from, to breaker.State) {
	breakerChanges.WithLabelValues(name, to.String()).Inc()
	if to == breaker.Open {
		slog.Error("circuit opened: an outside service keeps failing, so calls to it are paused", "service", name, "from", from.String())
		return
	}
	slog.Info("circuit changed", "service", name, "from", from.String(), "to", to.String())
}

// JobDone is a job worker's OnDone: it counts and times the attempt.
func JobDone(kind, outcome string, took time.Duration) {
	jobAttempts.WithLabelValues(kind, outcome).Inc()
	jobSeconds.WithLabelValues(kind).Observe(took.Seconds())
}
