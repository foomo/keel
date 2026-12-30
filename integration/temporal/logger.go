package keeltemporal

import (
	"fmt"
	"strings"

	tlog "go.temporal.io/sdk/log"
	"go.uber.org/zap"
)

// logger adapts a [zap.Logger] to the Temporal SDK logger interface.
type logger struct {
	l *zap.Logger
}

// The SDK wraps loggers without these interfaces, which hides the caller.
var (
	_ tlog.WithLogger      = (*logger)(nil)
	_ tlog.WithSkipCallers = (*logger)(nil)
)

// NewLogger returns a Temporal SDK logger that writes to l. Key-value pairs
// are converted to zap fields with lower-cased keys, and zap fields are passed
// through unchanged. It panics if l is nil.
func NewLogger(l *zap.Logger) *logger {
	return &logger{
		l: l.WithOptions(zap.AddCallerSkip(1)),
	}
}

// Debug logs msg at debug level.
func (t *logger) Debug(msg string, keyvals ...any) {
	t.l.Debug(msg, t.fields(keyvals...)...)
}

// Info logs msg at info level, or at error level if any element of keyvals
// equals "Error".
func (t *logger) Info(msg string, keyvals ...any) {
	// TODO check with temporal why errors are being logged as info!
	for _, keyval := range keyvals {
		if keyval == "Error" {
			t.l.Error(msg, t.fields(keyvals...)...)
			return
		}
	}

	t.l.Info(msg, t.fields(keyvals...)...)
}

// Warn logs msg at warn level.
func (t *logger) Warn(msg string, keyvals ...any) {
	t.l.Warn(msg, t.fields(keyvals...)...)
}

// Error logs msg at error level.
func (t *logger) Error(msg string, keyvals ...any) {
	t.l.Error(msg, t.fields(keyvals...)...)
}

// With returns a logger that adds keyvals to every entry.
func (t *logger) With(keyvals ...any) tlog.Logger {
	// lazy, as the entries may be below the enabled level
	return &logger{l: t.l.WithLazy(t.fields(keyvals...)...)}
}

// WithCallerSkip returns a logger that skips depth more stack frames when it
// determines the caller of an entry. The SDK calls it when it wraps the logger.
func (t *logger) WithCallerSkip(depth int) tlog.Logger {
	return &logger{l: t.l.WithOptions(zap.AddCallerSkip(depth))}
}

// fields converts Temporal key-value pairs into zap fields. A trailing key
// without a value is logged under the "undefined" key.
func (t *logger) fields(keyvals ...any) []zap.Field {
	var fields []zap.Field

	for i := 0; i < len(keyvals); i++ {
		if value, ok := keyvals[i].(zap.Field); ok {
			fields = append(fields, value)
		} else if value, ok := keyvals[i].(string); ok && len(keyvals) > i+2 {
			fields = append(fields, zap.Any(strings.ToLower(value), keyvals[i+1]))
			i++
		} else if len(keyvals) > i+1 {
			fields = append(fields, zap.Any(strings.ToLower(fmt.Sprintf("%v", keyvals[i])), keyvals[i+1]))
			i++
		} else {
			fields = append(fields, zap.Any("undefined", keyvals[i]))
		}
	}

	return fields
}
