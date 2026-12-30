package observe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "rcagentx"

// SetupTracing turns on OpenTelemetry tracing when
// OTEL_EXPORTER_OTLP_ENDPOINT is set, sending spans over OTLP/HTTP to that
// collector (Grafana Tempo, Jaeger, Honeycomb and most others accept it).
// Without the setting nothing is recorded or sent and the returned shutdown
// does nothing.
//
// The standard OTEL_EXPORTER_OTLP_HEADERS setting carries the collector's
// credentials. OTEL_TRACES_SAMPLE_RATIO (0 to 1, default 0.1) is the share of
// requests traced; a request that arrives already traced keeps its caller's
// decision.
func SetupTracing(ctx context.Context, service string) (shutdown func(context.Context) error, err error) {
	noop := func(context.Context) error { return nil }
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" {
		return noop, nil
	}
	ratio := 0.1
	if v := os.Getenv("OTEL_TRACES_SAMPLE_RATIO"); v != "" {
		ratio, err = strconv.ParseFloat(v, 64)
		if err != nil || ratio < 0 || ratio > 1 {
			return noop, errors.New("observe: OTEL_TRACES_SAMPLE_RATIO must be a number from 0 to 1")
		}
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		// The endpoint and headers may hold credentials; do not echo them.
		return noop, errors.New("observe: the OTLP trace exporter settings are not valid")
	}
	res, err := resource.New(ctx, resource.WithAttributes(
		attribute.String("service.name", service),
		attribute.String("deployment.environment", envOr("ENVIRONMENT", "development")),
		attribute.String("service.version", envOr("RELEASE", "dev")),
	))
	if err != nil {
		return noop, fmt.Errorf("observe: trace resource: %w", err)
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(5*time.Second)),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(ratio))),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	return provider.Shutdown, nil
}

// Trace records one span per request, named by the matched route pattern (the
// same rule as HTTPMetrics: never the raw path, which holds ids). Query
// strings and bodies are never recorded. A sampled request's trace id is
// returned in the X-Trace-Id header so a report can be matched to its trace.
func Trace(route func(*http.Request) string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := otel.Tracer(tracerName).Start(ctx, r.Method, trace.WithSpanKind(trace.SpanKindServer))
			defer span.End()
			if sc := span.SpanContext(); sc.IsSampled() {
				w.Header().Set("X-Trace-Id", sc.TraceID().String())
			}
			rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r.WithContext(ctx))

			pattern := route(r)
			if pattern == "" {
				pattern = "unmatched"
			}
			span.SetName(r.Method + " " + pattern)
			span.SetAttributes(
				attribute.String("http.request.method", r.Method),
				attribute.String("http.route", pattern),
				attribute.Int("http.response.status_code", rec.status),
			)
			if rec.status >= 500 {
				span.SetStatus(codes.Error, http.StatusText(rec.status))
			}
		})
	}
}

// Span starts a span for a piece of work inside a request or a job. Always
// call the returned end function, passing the error the work ended with.
func Span(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, func(error)) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, name, trace.WithAttributes(attrs...))
	return ctx, func(err error) {
		if err != nil && !errors.Is(err, context.Canceled) {
			span.RecordError(err)
			span.SetStatus(codes.Error, "failed")
		}
		span.End()
	}
}

// TraceID is the current trace's id, or "" when the request is not traced.
func TraceID(ctx context.Context) string {
	if sc := trace.SpanContextFromContext(ctx); sc.IsSampled() {
		return sc.TraceID().String()
	}
	return ""
}

// TracedTransport wraps the transport of a client that calls an outside
// service, so each call is a child span and carries the trace onwards. URLs
// are recorded without their query strings.
func TracedTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return otelhttp.NewTransport(base)
}
