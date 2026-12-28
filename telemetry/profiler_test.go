package telemetry_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// TestNewProfiler_logs asserts a missing server address and failed uploads are
// logged.
//
//nolint:paralleltest // replaces the global logger and tracer provider
func TestNewProfiler_logs(t *testing.T) {
	run := func(t *testing.T, address string) *observer.ObservedLogs {
		t.Helper()
		t.Setenv("PYROSCOPE_ADHOC_SERVER_ADDRESS", address)

		core, logs := observer.New(zap.WarnLevel)
		t.Cleanup(zap.ReplaceGlobals(zap.New(core)))

		provider := otel.GetTracerProvider()

		t.Cleanup(func() { otel.SetTracerProvider(provider) })

		p, err := telemetry.NewProfiler(t.Context())
		require.NoError(t, err)
		p.Flush(true)
		require.NoError(t, p.Stop())

		return logs
	}

	t.Run("no address", func(t *testing.T) {
		logs := run(t, "")
		require.Equal(t, 1, logs.Len())
		assert.Contains(t, logs.All()[0].Message, "PYROSCOPE_ADHOC_SERVER_ADDRESS")
	})

	t.Run("failed upload", func(t *testing.T) {
		svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer svr.Close()

		assert.NotZero(t, run(t, svr.URL).FilterLevelExact(zap.ErrorLevel).Len())
	})
}
