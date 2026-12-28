package keeltest_test

import (
	"testing"

	"github.com/foomo/keel/keeltest"
	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestWithTracerProvider(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	svr := keeltest.NewServer(t,
		keeltest.WithTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))),
	)

	_, span := svr.Tracer().Start(t.Context(), "test")
	span.End()

	require.Len(t, recorder.Ended(), 1)
	assert.Equal(t, telemetry.Name, recorder.Ended()[0].InstrumentationScope().Name)
}

func TestWithMeterProvider(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	svr := keeltest.NewServer(t,
		keeltest.WithMeterProvider(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))),
	)

	counter, err := svr.Meter().Int64Counter("test")
	require.NoError(t, err)
	counter.Add(t.Context(), 1)

	var data metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &data))
	require.Len(t, data.ScopeMetrics, 1)
	assert.Equal(t, telemetry.Name, data.ScopeMetrics[0].Scope.Name)
}
