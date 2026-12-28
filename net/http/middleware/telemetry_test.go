package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.uber.org/zap"
)

// TestTelemetry_urlQuery asserts query strings do not end up in spans.
func TestTelemetry_urlQuery(t *testing.T) {
	t.Parallel()

	for target, expected := range map[string]string{
		"/reset?token=secret": "REDACTED",
		"/reset":              "",
	} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			recorder := tracetest.NewSpanRecorder()
			handler := middleware.Telemetry(
				middleware.TelemetryWithOtelOpts(
					otelhttp.WithTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))),
				),
			)(zap.NewNop(), "test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))

			spans := recorder.Ended()
			require.Len(t, spans, 1)

			attrs := attribute.NewSet(spans[0].Attributes()...)
			query, ok := attrs.Value(semconv.URLQueryKey)
			assert.Equal(t, expected != "", ok)
			assert.Equal(t, expected, query.AsString())
		})
	}
}
