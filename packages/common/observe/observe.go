// Package observe is how the services report on themselves: structured logs,
// error reports to Sentry, and Prometheus metrics.
//
// Everything here is optional at runtime. Without SENTRY_DSN no errors leave
// the process, and without METRICS_ADDR no metrics port is opened, so local
// development needs no setup.
package observe

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/getsentry/sentry-go"
)

// Setup installs the process-wide logger for service and, when SENTRY_DSN is
// set, sends every error-level log line to Sentry. Call the returned function
// before exiting so queued reports are delivered.
//
// Reporting hangs off the logger on purpose: anything worth an error log is
// worth an alert, and no call site needs to know Sentry exists.
func Setup(service string) (flush func(), err error) {
	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, nil).
		WithAttrs([]slog.Attr{slog.String("service", service)})
	flush = func() {}

	if dsn := os.Getenv("SENTRY_DSN"); dsn != "" {
		err = sentry.Init(sentry.ClientOptions{
			Dsn:         dsn,
			Environment: envOr("APP_ENV", "development"),
			Release:     os.Getenv("RELEASE"),
			ServerName:  service,
			// Never attach request bodies, headers, cookies or IP addresses.
			SendDefaultPII: false,
		})
		if err == nil {
			handler = &reporter{Handler: handler, service: service}
			flush = func() { sentry.Flush(3 * time.Second) }
		}
	}

	slog.SetDefault(slog.New(handler))
	return flush, err
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// reporter forwards error-level records to Sentry and then logs them as usual.
type reporter struct {
	slog.Handler
	service string
}

// maxAttrLen keeps one oversized attribute (a stack trace, say) from bloating a report.
const maxAttrLen = 8 << 10

func (r *reporter) Handle(ctx context.Context, rec slog.Record) error {
	if rec.Level >= slog.LevelError {
		event := sentry.NewEvent()
		event.Level = sentry.LevelError
		event.Message = rec.Message
		event.Logger = "slog"
		event.Timestamp = rec.Time
		event.Tags = map[string]string{"service": r.service}
		details := sentry.Context{}
		rec.Attrs(func(a slog.Attr) bool {
			value := a.Value.Resolve().String()
			if len(value) > maxAttrLen {
				value = value[:maxAttrLen]
			}
			details[a.Key] = value
			return true
		})
		event.Contexts["log"] = details
		// Group by what failed, not by the per-request details.
		event.Fingerprint = []string{r.service, rec.Message}
		sentry.CaptureEvent(event)
	}
	return r.Handler.Handle(ctx, rec)
}

func (r *reporter) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &reporter{Handler: r.Handler.WithAttrs(attrs), service: r.service}
}

func (r *reporter) WithGroup(name string) slog.Handler {
	return &reporter{Handler: r.Handler.WithGroup(name), service: r.service}
}
