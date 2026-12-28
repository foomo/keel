package otel_test

import (
	"errors"
	"testing"

	"github.com/foomo/keel/internal/otel"
	"github.com/foomo/keel/log"
	"github.com/go-logr/logr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// TestLogger_oddKeysAndValues asserts a key without a value is logged instead
// of causing a panic.
func TestLogger_oddKeysAndValues(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)

	require.NotPanics(t, func() {
		otel.NewLogger(zap.New(core)).Info(0, "msg", "a", 1, "b")
	})

	require.Equal(t, 1, logs.Len())
	assert.Equal(t, map[string]any{"a": int64(1), "b": "<no-value>"}, logs.All()[0].ContextMap())
}

// TestLogger_error asserts the error is part of the entry.
func TestLogger_error(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)

	otel.NewLogger(zap.New(core)).Error(errors.New("boom"), "export failed", "a", 1)

	require.Equal(t, 1, logs.Len())
	assert.Equal(t, "export failed", logs.All()[0].Message)
	assert.Equal(t, map[string]any{
		"error_type":        "*errors.errorString",
		"exception_message": "boom",
		"a":                 int64(1),
	}, logs.All()[0].ContextMap())
}

// TestLogger_verbosity asserts OpenTelemetry warnings, logged with verbosity 1,
// are written at warn level, while its info (4) and debug (8) messages are not
// written.
func TestLogger_verbosity(t *testing.T) {
	level := log.AtomicLevel().Level()

	t.Cleanup(func() { log.AtomicLevel().SetLevel(level) })

	tests := []struct {
		level zapcore.Level
		want  int
	}{
		{zap.DebugLevel, 1},
		{zap.InfoLevel, 1},
		{zap.WarnLevel, 1},
		{zap.ErrorLevel, 0},
	}

	for _, tt := range tests {
		t.Run(tt.level.String(), func(t *testing.T) {
			log.AtomicLevel().SetLevel(tt.level)

			core, logs := observer.New(log.AtomicLevel())
			l := logr.New(otel.NewLogger(zap.New(core)))
			l.V(1).Info("warning")
			l.V(4).Info("info")
			l.V(8).Info("debug")

			require.Equal(t, tt.want, logs.Len())

			for _, entry := range logs.All() {
				assert.Equal(t, zap.WarnLevel, entry.Level)
				assert.Equal(t, "warning", entry.Message)
			}
		})
	}
}
