package otel

import (
	"fmt"

	"github.com/go-logr/logr"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/foomo/keel/log"
)

// verbosityWarn is the logr verbosity OpenTelemetry logs warnings with, see
// [go.opentelemetry.io/otel.SetLogger].
const verbosityWarn = 1

// Logger is a [logr.LogSink] writing to a zap logger, used as the
// OpenTelemetry internal logger.
type Logger struct {
	l *zap.Logger
}

// NewLogger returns a [Logger] writing to l.
func NewLogger(l *zap.Logger) Logger {
	return Logger{l: l}
}

// Init implements [logr.LogSink] and does nothing.
func (l Logger) Init(info logr.RuntimeInfo) {
}

// Enabled reports whether the logr verbosity level is enabled by the global
// keel log level. Verbosity 1 maps to zap warn, all others to the negated zap
// level.
func (l Logger) Enabled(level int) bool {
	if level == verbosityWarn {
		return log.AtomicLevel().Enabled(zapcore.WarnLevel)
	}

	return log.AtomicLevel().Enabled(zapcore.Level(-1 * level)) //nolint:gosec
}

// Info logs msg at zap warn level for verbosity 1, else at zap info level.
func (l Logger) Info(level int, msg string, keysAndValues ...any) {
	if level == verbosityWarn {
		l.l.Warn(msg, l.fields(keysAndValues)...)
		return
	}

	l.l.Info(msg, l.fields(keysAndValues)...)
}

// Error logs msg and err at zap error level. A nil err adds nothing.
func (l Logger) Error(err error, msg string, keysAndValues ...any) {
	log.WithError(l.l, err).Error(msg, l.fields(keysAndValues)...)
}

// WithValues returns a sink with keysAndValues added as fields.
func (l Logger) WithValues(keysAndValues ...any) logr.LogSink {
	return NewLogger(l.l.With(l.fields(keysAndValues)...))
}

// WithName returns a sink with name appended to the logger name.
func (l Logger) WithName(name string) logr.LogSink {
	return NewLogger(l.l.Named(name))
}

// fields converts alternating keys and values to zap fields. A trailing key
// without a value is logged with the value "<no-value>".
func (l Logger) fields(keysAndValues []any) []zap.Field {
	ret := make([]zap.Field, 0, (len(keysAndValues)+1)/2)
	for i := 0; i < len(keysAndValues); i += 2 {
		var value any = "<no-value>"
		if i+1 < len(keysAndValues) {
			value = keysAndValues[i+1]
		}

		ret = append(ret, zap.Any(fmt.Sprintf("%v", keysAndValues[i]), value))
	}

	return ret
}
