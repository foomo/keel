package roundtripware

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/avast/retry-go/v4"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"go.uber.org/zap"
)

// maxRejectedBody is the number of bytes read from the body of a rejected
// response, so that its connection can be reused.
const maxRejectedBody = 64 << 10

type (
	// RetryOptions configures the [Retry] RoundTripware.
	RetryOptions struct {
		// Handler classifies a response; a non-nil error triggers a retry.
		Handler      RetryHandler
		ctx          context.Context
		retryIf      retry.RetryIfFunc
		retryOptions []retry.Option
	}
	// RetryHandler returns a non-nil error if the response should be retried.
	RetryHandler func(*http.Response) error
	// RetryOption configures [RetryOptions].
	RetryOption func(*RetryOptions)
)

// GetDefaultRetryOptions returns the default options, which retry responses with
// status 408, 429 or 5xx using the retry-go defaults. All other responses are
// returned without an error, so check their status.
func GetDefaultRetryOptions() RetryOptions {
	return RetryOptions{
		Handler: func(resp *http.Response) error {
			switch {
			case resp.StatusCode == http.StatusRequestTimeout,
				resp.StatusCode == http.StatusTooManyRequests,
				resp.StatusCode >= http.StatusInternalServerError:
				return fmt.Errorf("status code not ok: %d", resp.StatusCode)
			default:
				return nil
			}
		},
	}
}

// RetryWithAttempts applies [retry.Attempts].
func RetryWithAttempts(v uint) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.Attempts(v))
	}
}

// RetryWithContext stops the retries when ctx is done, in addition to the context
// of the request. It does not cancel an attempt in progress.
func RetryWithContext(ctx context.Context) RetryOption {
	return func(o *RetryOptions) {
		o.ctx = ctx
	}
}

// RetryWithDelay applies [retry.Delay].
func RetryWithDelay(delay time.Duration) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.Delay(delay))
	}
}

// RetryWithMaxDelay applies [retry.MaxDelay].
func RetryWithMaxDelay(maxDelay time.Duration) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.MaxDelay(maxDelay))
	}
}

// RetryWithDelayType applies [retry.DelayType].
func RetryWithDelayType(delayType retry.DelayTypeFunc) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.DelayType(delayType))
	}
}

// RetryWithOnRetry applies [retry.OnRetry].
func RetryWithOnRetry(onRetry retry.OnRetryFunc) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.OnRetry(onRetry))
	}
}

// RetryWithLastErrorOnly applies [retry.LastErrorOnly].
func RetryWithLastErrorOnly(lastErrorOnly bool) RetryOption {
	return func(o *RetryOptions) {
		o.retryOptions = append(o.retryOptions, retry.LastErrorOnly(lastErrorOnly))
	}
}

// RetryWithRetryIf applies [retry.RetryIf]. A request whose body cannot be sent
// again is not retried, whatever retryIf returns.
func RetryWithRetryIf(retryIf retry.RetryIfFunc) RetryOption {
	return func(o *RetryOptions) {
		o.retryIf = retryIf
	}
}

// Retry returns a RoundTripware that retries requests failing with an error
// or rejected by the [RetryHandler]. It stops when the context of the request is
// done, also while waiting for the next attempt.
//
// Requests are retried regardless of their method. A server may have processed a
// POST or PATCH request although it failed, so it can be processed more than once.
//
// The request body is sent again using [http.Request.GetBody], which
// [http.NewRequest] sets for the common in-memory readers. A request with a body
// but without GetBody is sent only once.
//
// Rejected responses are closed. If all attempts fail, it returns the last response
// together with the retry-go error; up to 64 KiB of its body stay readable. An
// [http.Client] only returns the error.
func Retry(opts ...RetryOption) RoundTripware {
	o := GetDefaultRetryOptions()

	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}

	if o.retryIf == nil {
		o.retryIf = retry.IsRecoverable
	}

	return func(l *zap.Logger, next Handler) Handler {
		return func(req *http.Request) (*http.Response, error) {
			span := trace.SpanFromContext(req.Context())
			if span.IsRecording() {
				span.AddEvent("Retry")
			}

			ctx, cancel := context.WithCancelCause(req.Context())
			defer cancel(nil)

			if o.ctx != nil {
				stop := context.AfterFunc(o.ctx, func() { cancel(context.Cause(o.ctx)) }) //nolint:contextcheck // merges both contexts
				defer stop()

				// AfterFunc is asynchronous
				if o.ctx.Err() != nil {
					cancel(context.Cause(o.ctx)) //nolint:contextcheck // merges both contexts
				}
			}

			var (
				attempt int
				resp    *http.Response
			)

			hasBody := req.Body != nil && req.Body != http.NoBody
			replayable := !hasBody || req.GetBody != nil

			err := retry.Do(func() error { //nolint:contextcheck // gets the merged context as option
				attempt++

				attemptReq := req

				if attempt > 1 && hasBody {
					body, err := req.GetBody()
					if err != nil {
						replayable = false
						return err
					}

					// a RoundTripper must not change the original request
					attemptReq = req.WithContext(req.Context())
					attemptReq.Body = body
				}

				var err error

				if attempt > 1 && span.IsRecording() {
					span.SetAttributes(semconv.HTTPRequestResendCount(attempt - 1))
				}

				resp, err = next(attemptReq) //nolint:bodyclose
				if err == nil {
					err = o.Handler(resp)
				}

				if err != nil {
					closeRejected(resp)
				}

				return err
			}, slices.Concat(o.retryOptions, []retry.Option{
				retry.Context(ctx),
				retry.RetryIf(func(err error) bool { return replayable && o.retryIf(err) }),
			})...)

			// a RoundTripper must close the body, also if the request is not sent
			if attempt == 0 && hasBody {
				_ = req.Body.Close()
			}

			return resp, err
		}
	}
}

// closeRejected closes the body of resp and replaces it with a copy of its first
// [maxRejectedBody] bytes. Reading beyond them fails.
func closeRejected(resp *http.Response) {
	if resp == nil || resp.Body == nil {
		return
	}

	var buf bytes.Buffer

	original := resp.Body
	n, err := io.Copy(&buf, io.LimitReader(original, maxRejectedBody))
	_ = original.Close()

	if err == nil && n < maxRejectedBody {
		resp.Body = io.NopCloser(&buf)
	} else {
		resp.Body = io.NopCloser(io.MultiReader(&buf, original))
	}
}
