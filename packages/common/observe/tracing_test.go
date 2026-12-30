package observe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return rec
}

func TestTraceNamesSpansByRouteNotPath(t *testing.T) {
	rec := recordSpans(t)
	h := Trace(func(*http.Request) string { return "/v1/devices/{id}" })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if TraceID(r.Context()) == "" {
			t.Error("the handler's context carries no trace")
		}
		w.WriteHeader(http.StatusBadGateway)
	}))
	res := httptest.NewRecorder()
	h.ServeHTTP(res, httptest.NewRequest("DELETE", "/v1/devices/3f2a?token=secret", nil))

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("%d spans, want 1", len(spans))
	}
	s := spans[0]
	if s.Name() != "DELETE /v1/devices/{id}" {
		t.Fatalf("span name %q", s.Name())
	}
	for _, a := range s.Attributes() {
		if v := a.Value.Emit(); v == "/v1/devices/3f2a" || v == "token=secret" || v == "/v1/devices/3f2a?token=secret" {
			t.Fatalf("attribute %s leaks the raw path or query: %q", a.Key, v)
		}
	}
	if s.Status().Code.String() != "Error" {
		t.Fatalf("a 502 must mark the span as failed, got %v", s.Status().Code)
	}
	if res.Header().Get("X-Trace-Id") != s.SpanContext().TraceID().String() {
		t.Fatalf("X-Trace-Id %q does not match the trace", res.Header().Get("X-Trace-Id"))
	}
}

func TestSpanRecordsFailureButNotACancelledCaller(t *testing.T) {
	rec := recordSpans(t)
	_, end := Span(context.Background(), "invoice.issue")
	end(errors.New("boom"))
	_, end = Span(context.Background(), "invoice.issue")
	end(context.Canceled)

	spans := rec.Ended()
	if spans[0].Status().Code.String() != "Error" || spans[1].Status().Code.String() == "Error" {
		t.Fatalf("statuses: %v, %v", spans[0].Status().Code, spans[1].Status().Code)
	}
}

func TestSetupTracingIsOffWithoutAnEndpoint(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	shutdown, err := SetupTracing(context.Background(), "api")
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestSetupTracingRejectsABadSampleRatio(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://localhost:4318")
	t.Setenv("OTEL_TRACES_SAMPLE_RATIO", "lots")
	if _, err := SetupTracing(context.Background(), "api"); err == nil {
		t.Fatal("want an error")
	}
}
