package roundtripware

import (
	"fmt"
	"net/http"
	"runtime/debug"

	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"

	"github.com/foomo/keel/log"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
)

type (
	// RecoverOptions configures the [Recover] RoundTripware.
	RecoverOptions struct {
		// DisablePrintStack reports whether the stack trace is omitted from
		// the log entry.
		DisablePrintStack bool
	}
	// RecoverOption configures [RecoverOptions].
	RecoverOption func(options *RecoverOptions)
)

// GetDefaultRecoverOptions returns the default options, which include the
// stack trace.
func GetDefaultRecoverOptions() RecoverOptions {
	return RecoverOptions{
		DisablePrintStack: false,
	}
}

// RecoverWithDisablePrintStack sets [RecoverOptions.DisablePrintStack].
func RecoverWithDisablePrintStack(v bool) RecoverOption {
	return func(o *RecoverOptions) {
		o.DisablePrintStack = v
	}
}

// Recover returns a RoundTripware that recovers and logs panics from the next
// handler and returns them as an error. A panic value that is an error is
// wrapped. A [Retry] listed after Recover retries the request like any other
// failed one.
func Recover(opts ...RecoverOption) RoundTripware {
	options := GetDefaultRecoverOptions()

	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	return RecoverWithOptions(options)
}

// RecoverWithOptions is like [Recover] but takes fully populated options.
func RecoverWithOptions(opts RecoverOptions) RoundTripware {
	return func(l *zap.Logger, next Handler) Handler {
		return func(r *http.Request) (_ *http.Response, err error) {
			span := trace.SpanFromContext(r.Context())
			if span.IsRecording() {
				span.AddEvent("Recover")
			}

			defer func() {
				if e := recover(); e != nil {
					cause, ok := e.(error)
					if !ok {
						cause = fmt.Errorf("%v", e)
					}

					ll := log.WithError(l, cause)
					if !opts.DisablePrintStack {
						ll = log.WithAttributes(ll, semconv.ExceptionStacktrace(string(debug.Stack())))
					}

					ll.Error("recovering from panic")

					err = fmt.Errorf("recovered from panic: %w", cause)
				}
			}()

			return next(r)
		}
	}
}
