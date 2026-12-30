package middleware

import (
	"net/http"
	"time"

	keelhttp "github.com/foomo/keel/net/http"
	httplog "github.com/foomo/keel/net/http/log"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/foomo/keel/log"
	keelsemconv "github.com/foomo/keel/semconv"
)

type (
	// LoggerOptions configures the [Logger] middleware.
	LoggerOptions struct {
		// Message is the log message.
		Message string
		// MinWarnCode is the status code from which requests are logged at
		// warn level. Zero disables it.
		MinWarnCode int
		// MinErrorCode is the status code from which requests are logged at
		// error level. Zero disables it.
		MinErrorCode int
		// InjectLabeler reports whether a log labeler is injected into the
		// request so downstream handlers can add fields to the log entry.
		InjectLabeler bool
		// Level is the level for requests below MinWarnCode. The zero value is
		// info level.
		Level zapcore.Level
		// MinInfoDuration is the duration from which requests below MinWarnCode
		// are logged at least at info level, so slow requests stay visible when
		// Level is debug. Requests whose context ended (client gone, timeout)
		// are logged at least at info level too. Zero disables the duration check.
		MinInfoDuration time.Duration
	}
	// LoggerOption configures [LoggerOptions].
	LoggerOption func(*LoggerOptions)
)

// GetDefaultLoggerOptions returns the default options: message "handled http
// request", warn from 400, error from 500 and labeler injection enabled.
func GetDefaultLoggerOptions() LoggerOptions {
	return LoggerOptions{
		Message:       "handled http request",
		MinWarnCode:   400,
		MinErrorCode:  500,
		InjectLabeler: true,
	}
}

// Logger returns a middleware that logs one entry per request once the
// handler returns. The entry carries request fields, duration, status code,
// response size and any labeler fields; its level depends on the status code.
//
// No entry is logged if the next handler panics. List [Recover] before Logger to
// log such requests with status 500.
func Logger(opts ...LoggerOption) keelhttp.Middleware {
	options := GetDefaultLoggerOptions()

	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	return LoggerWithOptions(options)
}

// LoggerWithMessage sets the log message.
func LoggerWithMessage(v string) LoggerOption {
	return func(o *LoggerOptions) {
		o.Message = v
	}
}

// LoggerWithMinWarnCode sets the status code from which requests are logged
// at warn level. Defaults to 400.
func LoggerWithMinWarnCode(v int) LoggerOption {
	return func(o *LoggerOptions) {
		o.MinWarnCode = v
	}
}

// LoggerWithMinErrorCode sets the status code from which requests are logged
// at error level. Defaults to 500.
func LoggerWithMinErrorCode(v int) LoggerOption {
	return func(o *LoggerOptions) {
		o.MinErrorCode = v
	}
}

// LoggerWithInjectLabeler sets [LoggerOptions.InjectLabeler]. Defaults to true.
func LoggerWithInjectLabeler(v bool) LoggerOption {
	return func(o *LoggerOptions) {
		o.InjectLabeler = v
	}
}

// LoggerWithLevel sets the level for requests below MinWarnCode. Defaults to
// info. Use debug to keep successful requests out of production logs.
func LoggerWithLevel(v zapcore.Level) LoggerOption {
	return func(o *LoggerOptions) {
		o.Level = v
	}
}

// LoggerWithMinInfoDuration sets the duration from which requests below
// MinWarnCode are logged at least at info level. Zero disables it.
func LoggerWithMinInfoDuration(v time.Duration) LoggerOption {
	return func(o *LoggerOptions) {
		o.MinInfoDuration = v
	}
}

// LoggerWithOptions is like [Logger] but takes fully populated options.
func LoggerWithOptions(opts LoggerOptions) keelhttp.Middleware {
	return func(l *zap.Logger, name string, next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			span := trace.SpanFromContext(r.Context())
			if span.IsRecording() {
				span.AddEvent("Logger")
			}

			start := time.Now()

			// wrap response write to get access to status & size
			wr := WrapResponseWriter(w)

			l := log.WithHTTPRequest(l, r)

			var labeler *log.Labeler

			if labeler == nil && opts.InjectLabeler {
				r, labeler = httplog.InjectLabelerIntoRequest(r)
			}

			next.ServeHTTP(wr, r)

			duration := time.Since(start)
			ctxErr := r.Context().Err()

			lvl := opts.level(wr.statusCode, duration, ctxErr)
			if !l.Core().Enabled(lvl) {
				return
			}

			l = log.WithAttributes(l,
				keelsemconv.Duration(duration),
				semconv.HTTPResponseStatusCode(wr.StatusCode()),
				semconv.HTTPResponseSize(wr.Size()),
			)

			if labeler != nil {
				l = l.With(labeler.Get()...)
			}

			if ctxErr != nil {
				l = log.WithAttributes(l, keelsemconv.ContextError(ctxErr))
			}

			if ce := l.Check(lvl, opts.Message); ce != nil {
				ce.Write()
			}
		})
	}
}

// level returns the log level for a handled request.
func (o LoggerOptions) level(statusCode int, duration time.Duration, ctxErr error) zapcore.Level {
	switch {
	case o.MinErrorCode > 0 && statusCode >= o.MinErrorCode:
		return zapcore.ErrorLevel
	case o.MinWarnCode > 0 && statusCode >= o.MinWarnCode:
		return zapcore.WarnLevel
	case o.Level < zapcore.InfoLevel && (ctxErr != nil || (o.MinInfoDuration > 0 && duration >= o.MinInfoDuration)):
		return zapcore.InfoLevel
	default:
		return o.Level
	}
}
