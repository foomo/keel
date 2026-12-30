package keeltemporal_test

import (
	"testing"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// TestLogger_fields asserts key-value pairs and zap fields are both logged,
// whatever their order and number.
func TestLogger_fields(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		keyvals  []any
		expected map[string]any
	}{
		{name: "none", expected: map[string]any{}},
		{name: "pairs", keyvals: []any{"WorkflowID", "a", "Attempt", 1}, expected: map[string]any{"workflowid": "a", "attempt": int64(1)}},
		{name: "field between pairs", keyvals: []any{"A", "a", zap.String("Field", "f"), "B", "b"}, expected: map[string]any{"a": "a", "Field": "f", "b": "b"}},
		{name: "key is no string", keyvals: []any{1, "a"}, expected: map[string]any{"1": "a"}},
		{name: "key without value", keyvals: []any{"A", "a", "B"}, expected: map[string]any{"a": "a", "undefined": "B"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zap.DebugLevel)
			l := keeltemporal.NewLogger(zap.New(core))

			l.Debug("message", tt.keyvals...)
			l.With(tt.keyvals...).Debug("message")

			for _, entry := range logs.TakeAll() {
				assert.Equal(t, tt.expected, entry.ContextMap())
			}
		})
	}
}

// TestLogger_level asserts the level of each method. The SDK logs some errors at
// info level, which are raised to error level.
func TestLogger_level(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zap.DebugLevel)
	l := keeltemporal.NewLogger(zap.New(core))

	l.Debug("message")
	l.Info("message")
	l.Info("message", "Error", "failed")
	l.Warn("message")
	l.Error("message")

	var levels []zapcore.Level
	for _, entry := range logs.All() {
		levels = append(levels, entry.Level)
	}

	assert.Equal(t, []zapcore.Level{zap.DebugLevel, zap.InfoLevel, zap.ErrorLevel, zap.WarnLevel, zap.ErrorLevel}, levels)
}
