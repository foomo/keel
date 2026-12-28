package telemetry_test

import (
	"bytes"
	"testing"

	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestLatencyViews(t *testing.T) {
	t.Parallel()

	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(telemetry.LatencyViews()...))
	meter := mp.Meter("test")

	for _, name := range []string{"rpc.server.call.duration", "rpc.client.call.duration", "temporal_request_latency"} {
		h, err := meter.Float64Histogram(name)
		require.NoError(t, err)
		h.Record(t.Context(), 30)
	}

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))

	var seen int

	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			seen++

			data, ok := m.Data.(metricdata.Histogram[float64])
			require.True(t, ok)
			require.Len(t, data.DataPoints, 1)
			assert.Subset(t, data.DataPoints[0].Bounds, []float64{15, 30, 60, 120}, m.Name)
		}
	}

	assert.Equal(t, 3, seen)
}

// TestNewStdOutMeterProvider_writer asserts a writer passed as an option is used
// with and without pretty printing.
//
//nolint:paralleltest // replaces the global meter provider
func TestNewStdOutMeterProvider_writer(t *testing.T) {
	for _, pretty := range []string{"true", "false"} {
		t.Run("pretty print "+pretty, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_STDOUT_PRETTY_PRINT", pretty)

			previous := otel.GetMeterProvider()

			t.Cleanup(func() { otel.SetMeterProvider(previous) })

			var buf bytes.Buffer

			provider, err := telemetry.NewStdOutMeterProvider(t.Context(), stdoutmetric.WithWriter(&buf))
			require.NoError(t, err)

			counter, err := provider.Meter("test").Int64Counter("orders")
			require.NoError(t, err)
			counter.Add(t.Context(), 1)

			// flushes the metrics
			sdkProvider, ok := provider.(*sdkmetric.MeterProvider)
			require.True(t, ok)
			require.NoError(t, sdkProvider.Shutdown(t.Context()))

			assert.Contains(t, buf.String(), "orders")
		})
	}
}
