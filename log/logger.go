package log

import (
	"fmt"

	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/foomo/keel/env"
)

// config is the zap configuration of the last logger built by [NewLogger];
// atomicLevel is the level shared by all loggers built from it.
var (
	config      zap.Config
	atomicLevel = zap.NewAtomicLevelAt(zap.InfoLevel)
)

// Defaults of LOG_LEVEL and LOG_FORMAT.
const (
	defaultLevel  = "info"
	defaultFormat = "json"
)

// init installs a logger configured from LOG_LEVEL and LOG_FORMAT as the zap
// global logger. It must not panic on invalid values, as this would stop the
// program before main.
func init() {
	level := env.Get("LOG_LEVEL", defaultLevel)
	format := env.Get("LOG_FORMAT", defaultFormat)

	if format == "" {
		format = defaultFormat
	}

	var warnings []string

	if _, err := zapcore.ParseLevel(level); err != nil {
		warnings = append(warnings, fmt.Sprintf("invalid LOG_LEVEL %q, using %q", level, defaultLevel))
		level = defaultLevel
	}

	l, err := newLogger(level, format)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("invalid LOG_FORMAT %q, using %q", format, defaultFormat))
		l = NewLogger(level, defaultFormat)
	}

	zap.ReplaceGlobals(l)

	for _, warning := range warnings {
		l.Warn(warning)
	}
}

// NewLogger builds a production zap logger with the given level (e.g. "info")
// and encoding ("json" or "console") and stores its configuration as the
// package configuration. It sets the shared [AtomicLevel] to level. Caller
// and stack traces are disabled unless level enables debug, overridable via
// LOG_DISABLE_CALLER and LOG_DISABLE_STACKTRACE. It panics if level is
// invalid or the logger cannot be built. The result is not installed as the
// global logger.
func NewLogger(level, encoding string) *zap.Logger {
	l, err := newLogger(level, encoding)
	if err != nil {
		panic(err)
	}

	return l
}

// newLogger is like [NewLogger] but returns an error instead of panicking.
func newLogger(level, encoding string) (*zap.Logger, error) {
	config = zap.NewProductionConfig()

	if value, err := zapcore.ParseLevel(level); err != nil {
		return nil, err
	} else {
		atomicLevel.SetLevel(value)
	}

	config.Encoding = encoding
	config.Level = atomicLevel
	config.EncoderConfig.TimeKey = "time"

	config.EncoderConfig.EncodeTime = zapcore.RFC3339NanoTimeEncoder
	if encoding == "console" {
		config.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}

	config.EncoderConfig.CallerKey = AttributeKey(semconv.CodeFilePathKey)
	config.EncoderConfig.StacktraceKey = AttributeKey(semconv.CodeStacktraceKey)
	config.EncoderConfig.EncodeCaller = zapcore.FullCallerEncoder

	config.DisableCaller = env.GetBool("LOG_DISABLE_CALLER", !config.Level.Enabled(zap.DebugLevel))
	config.DisableStacktrace = env.GetBool("LOG_DISABLE_STACKTRACE", !config.Level.Enabled(zap.DebugLevel))

	return config.Build()
}

// Logger returns the zap global logger.
func Logger() *zap.Logger {
	return zap.L()
}

// AtomicLevel returns the level shared by loggers built with [NewLogger].
// Changing it adjusts their level at runtime.
func AtomicLevel() zap.AtomicLevel {
	return atomicLevel
}

// IsDisableCaller reports whether caller annotation is disabled.
func IsDisableCaller() bool {
	return config.DisableCaller
}

// IsDisableStacktrace reports whether automatic stack traces are disabled.
func IsDisableStacktrace() bool {
	return config.DisableStacktrace
}

// SetDisableCaller sets whether caller annotation is disabled and, if the
// value changed, rebuilds and installs the zap global logger. It returns an
// error if the logger cannot be built. Loggers obtained before the call are not
// affected. It is not safe for concurrent use.
func SetDisableCaller(value bool) error {
	if value == config.DisableCaller {
		return nil
	}

	config.DisableCaller = value

	l, err := config.Build()
	if err != nil {
		return err
	}

	zap.ReplaceGlobals(l)

	return nil
}

// SetDisableStacktrace sets whether automatic stack traces are disabled and,
// if the value changed, rebuilds and installs the zap global logger. It
// returns an error if the logger cannot be built. Loggers obtained before the
// call are not affected. It is not safe for concurrent use.
func SetDisableStacktrace(value bool) error {
	if value == config.DisableStacktrace {
		return nil
	}

	config.DisableStacktrace = value

	l, err := config.Build()
	if err != nil {
		return err
	}

	zap.ReplaceGlobals(l)

	return nil
}
