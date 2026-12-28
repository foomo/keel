package telemetry_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// TestNewProfiler_logs asserts a missing server address and failed uploads are
// logged, and that credentials in the address are neither logged nor returned.
//
//nolint:paralleltest // replaces the global logger and tracer provider
func TestNewProfiler_logs(t *testing.T) {
	run := func(t *testing.T, address string) *observer.ObservedLogs {
		t.Helper()
		t.Setenv("PYROSCOPE_ADHOC_SERVER_ADDRESS", address)

		core, logs := observer.New(zap.DebugLevel)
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

		logs := run(t, strings.Replace(svr.URL, "http://", "http://user:s3cret@", 1))
		assert.NotZero(t, logs.FilterLevelExact(zap.ErrorLevel).Len())

		for _, entry := range logs.All() {
			assert.NotContains(t, entry.Message, "s3cret")
		}
	})

	t.Run("invalid address", func(t *testing.T) {
		t.Setenv("PYROSCOPE_ADHOC_SERVER_ADDRESS", "http://user:s3cret%zz@localhost")

		_, err := telemetry.NewProfiler(t.Context())
		require.ErrorContains(t, err, "PYROSCOPE_ADHOC_SERVER_ADDRESS")
		assert.NotContains(t, err.Error(), "s3cret")
	})
}
