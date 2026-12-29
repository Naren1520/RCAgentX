package observe

import (
	"log/slog"

	"github.com/getsentry/sentry-go"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestHTTPMetricsUsesRoutePatternNotPath(t *testing.T) {
	handler := HTTPMetrics(func(*http.Request) string { return "/v1/devices/{id}" })(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/devices/secret-id-123", nil))

	if got := testutil.ToFloat64(httpRequests.WithLabelValues("GET", "/v1/devices/{id}", "418")); got != 1 {
		t.Fatalf("want 1 request counted under the route pattern, got %v", got)
	}

	rec := httptest.NewRecorder()
	unmatched := HTTPMetrics(func(*http.Request) string { return "" })(http.NotFoundHandler())
	unmatched.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/wp-admin/x", nil))

	families, err := Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			for _, label := range metric.GetLabel() {
				if strings.Contains(label.GetValue(), "secret-id-123") || strings.Contains(label.GetValue(), "wp-admin") {
					t.Fatalf("raw path leaked into metric %s label %s", family.GetName(), label.GetName())
				}
			}
		}
	}
}

func TestSetupWithoutDSNIsANoOp(t *testing.T) {
	t.Setenv("SENTRY_DSN", "")
	flush, err := Setup("test")
	if err != nil {
		t.Fatal(err)
	}
	flush()
}

// An error log must reach Sentry with its attributes, and still be logged.
func TestErrorLogsBecomeReports(t *testing.T) {
	transport := &sentry.MockTransport{}
	if err := sentry.Init(sentry.ClientOptions{Dsn: "https://key@example.invalid/1", Transport: transport}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	logger := slog.New(&reporter{Handler: slog.NewJSONHandler(&out, nil), service: "test"}).With("request_id", "r1")

	logger.Info("fine")
	logger.Error("request failed", "err", "db down")

	events := transport.Events()
	if len(events) != 1 {
		t.Fatalf("want exactly one report (info must not report), got %d", len(events))
	}
	if events[0].Message != "request failed" || events[0].Contexts["log"]["err"] != "db down" || events[0].Tags["service"] != "test" {
		t.Fatalf("report is missing details: %+v %+v", events[0].Message, events[0].Contexts["log"])
	}
	if !strings.Contains(out.String(), "request failed") || !strings.Contains(out.String(), "fine") {
		t.Fatal("records must still be written to the log")
	}
}
