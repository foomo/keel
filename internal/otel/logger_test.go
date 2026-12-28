package otel_test

import (
	"testing"

	"github.com/foomo/keel/internal/otel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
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
