package roundtripware_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/avast/retry-go/v4"
	"github.com/foomo/keel/net/http/roundtripware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

func ExampleRetry() {
	var requests atomic.Int32

	// the server fails twice before it recovers
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer svr.Close()

	client := &http.Client{
		Transport: roundtripware.NewRoundTripper(zap.NewNop(), svr.Client().Transport,
			roundtripware.Retry(
				roundtripware.RetryWithAttempts(5),
				roundtripware.RetryWithDelay(time.Millisecond),
				roundtripware.RetryWithMaxDelay(10*time.Millisecond),
				roundtripware.RetryWithOnRetry(func(_ uint, err error) {
					fmt.Println("retry:", err)
				}),
			),
		),
	}

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, svr.URL, nil)
	if err != nil {
		panic(err)
	}

	resp, err := client.Do(req)
	if err != nil {
		panic(err)
	}

	defer resp.Body.Close()

	fmt.Println(resp.StatusCode)
	// Output:
	// retry: status code not ok: 503
	// retry: status code not ok: 503
	// 200
}

// trackedBody records whether it was closed.
type trackedBody struct {
	io.Reader

	closed atomic.Bool
}

func (b *trackedBody) Close() error {
	b.closed.Store(true)
	return nil
}

// newRetryClient returns a client with its own connection pool and [roundtripware.Retry].
func newRetryClient(t *testing.T, opts ...roundtripware.RetryOption) *http.Client {
	t.Helper()

	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)

	return &http.Client{
		Transport: roundtripware.NewRoundTripper(zaptest.NewLogger(t), transport, roundtripware.Retry(opts...)),
	}
}

// newRetryServer returns a server that answers the first failures requests with
// 503 and echoes the request body afterwards.
func newRetryServer(t *testing.T, failures int32) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var requests atomic.Int32

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)

		if requests.Add(1) <= failures {
			w.WriteHeader(http.StatusServiceUnavailable)
		}

		_, _ = w.Write(body)
	}))
	t.Cleanup(svr.Close)

	return svr, &requests
}

// TestRetry_context asserts the wait between attempts ends with the request
// context as well as with the one passed to [roundtripware.RetryWithContext].
func TestRetry_context(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		requestLimit bool
		retryLimit   bool
	}{
		{name: "request context", requestLimit: true},
		{name: "retry context", retryLimit: true},
		{name: "both", requestLimit: true, retryLimit: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			svr, requests := newRetryServer(t, 100)

			limited, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			defer cancel()

			requestCtx, retryCtx := t.Context(), t.Context()
			if tt.requestLimit {
				requestCtx = limited
			}

			if tt.retryLimit {
				retryCtx = limited
			}

			client := newRetryClient(t,
				roundtripware.RetryWithDelay(5*time.Second),
				roundtripware.RetryWithContext(retryCtx),
			)

			start := time.Now()
			err := doRetry(requestCtx, client, svr.URL, nil)

			require.ErrorIs(t, err, context.DeadlineExceeded)
			assert.Less(t, time.Since(start), 3*time.Second)
			assert.Equal(t, int32(1), requests.Load())
		})
	}
}

// TestRetry_contextDone asserts the request is not sent, but its body is closed, if
// one of the contexts is done before the first attempt.
func TestRetry_contextDone(t *testing.T) {
	t.Parallel()

	done, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name       string
		requestCtx context.Context
		retryCtx   context.Context
	}{
		{name: "request context", requestCtx: done, retryCtx: t.Context()},
		{name: "retry context", requestCtx: t.Context(), retryCtx: done},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			body := &trackedBody{Reader: strings.NewReader("payload")}
			req, err := http.NewRequestWithContext(tt.requestCtx, http.MethodPost, "http://localhost", body)
			require.NoError(t, err)

			handler := roundtripware.Retry(
				roundtripware.RetryWithAttempts(1),
				roundtripware.RetryWithContext(tt.retryCtx),
			)(zaptest.NewLogger(t), func(*http.Request) (*http.Response, error) {
				t.Error("request must not be sent")
				return nil, errors.New("unexpected")
			})

			resp, err := handler(req) //nolint:bodyclose
			require.ErrorIs(t, err, context.Canceled)
			assert.Nil(t, resp)
			assert.True(t, body.closed.Load())
		})
	}
}

// TestRetry_statusCode asserts only responses that may succeed later are retried
// by default. All others are returned without an error.
func TestRetry_statusCode(t *testing.T) {
	t.Parallel()

	tests := []struct {
		code  int
		retry bool
	}{
		{code: http.StatusOK},
		{code: http.StatusCreated},
		{code: http.StatusNoContent},
		{code: http.StatusFound},
		{code: http.StatusNotModified},
		{code: http.StatusBadRequest},
		{code: http.StatusNotFound},
		{code: http.StatusRequestTimeout, retry: true},
		{code: http.StatusTooManyRequests, retry: true},
		{code: http.StatusInternalServerError, retry: true},
		{code: http.StatusServiceUnavailable, retry: true},
	}

	for _, tt := range tests {
		t.Run(http.StatusText(tt.code), func(t *testing.T) {
			t.Parallel()

			var requests int

			handler := roundtripware.Retry(
				roundtripware.RetryWithAttempts(2),
				roundtripware.RetryWithDelay(time.Millisecond),
			)(zaptest.NewLogger(t), func(*http.Request) (*http.Response, error) {
				requests++
				return &http.Response{StatusCode: tt.code, Body: http.NoBody}, nil
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://localhost", nil)
			require.NoError(t, err)

			resp, err := handler(req)
			require.NotNil(t, resp)

			defer resp.Body.Close()

			assert.Equal(t, tt.code, resp.StatusCode)

			if tt.retry {
				require.ErrorContains(t, err, fmt.Sprintf("status code not ok: %d", tt.code))
				assert.Equal(t, 2, requests)
			} else {
				require.NoError(t, err)
				assert.Equal(t, 1, requests)
			}
		})
	}
}

// TestRetry_requestBody asserts every attempt sends the whole body, and that a
// body that cannot be replayed is only sent once.
func TestRetry_requestBody(t *testing.T) {
	t.Parallel()

	t.Run("replayable", func(t *testing.T) {
		t.Parallel()

		svr, requests := newRetryServer(t, 2)
		client := newRetryClient(t, roundtripware.RetryWithDelay(time.Millisecond))

		req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, svr.URL, strings.NewReader("payload"))
		require.NoError(t, err)

		resp, err := client.Do(req)
		require.NoError(t, err)

		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		assert.Equal(t, "payload", string(body))
		assert.Equal(t, int32(3), requests.Load())
	})

	t.Run("not replayable", func(t *testing.T) {
		t.Parallel()

		svr, requests := newRetryServer(t, 2)
		client := newRetryClient(t,
			roundtripware.RetryWithDelay(time.Millisecond),
			roundtripware.RetryWithRetryIf(func(error) bool { return true }),
		)

		// io.MultiReader hides the type, so the request has no GetBody
		err := doRetry(t.Context(), client, svr.URL, io.MultiReader(strings.NewReader("payload")))
		require.ErrorContains(t, err, "status code not ok")
		assert.Equal(t, int32(1), requests.Load())
	})
}

// TestRetry_responseBody asserts rejected responses are closed, while the body of
// the last one can still be read by outer RoundTripwares.
func TestRetry_responseBody(t *testing.T) {
	t.Parallel()

	var bodies []*trackedBody

	handler := roundtripware.Retry(
		roundtripware.RetryWithAttempts(3),
		roundtripware.RetryWithDelay(time.Millisecond),
	)(zaptest.NewLogger(t), func(*http.Request) (*http.Response, error) {
		body := &trackedBody{Reader: strings.NewReader("unavailable")}
		bodies = append(bodies, body)

		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: body}, nil
	})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost", nil)
	require.NoError(t, err)

	resp, err := handler(req)
	require.Error(t, err)
	require.NotNil(t, resp)

	defer resp.Body.Close()

	require.Len(t, bodies, 3)

	for _, body := range bodies {
		assert.True(t, body.closed.Load())
	}

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "unavailable", string(body))
}

// TestRetry_connectionReuse asserts all attempts share one connection.
func TestRetry_connectionReuse(t *testing.T) {
	t.Parallel()

	var connections, requests atomic.Int32

	svr := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) < 5 {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
		}
	}))
	svr.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			connections.Add(1)
		}
	}

	svr.Start()
	t.Cleanup(svr.Close)

	require.NoError(t, doRetry(t.Context(), newRetryClient(t, roundtripware.RetryWithDelay(time.Millisecond)), svr.URL, nil))
	assert.Equal(t, int32(5), requests.Load())
	assert.Equal(t, int32(1), connections.Load())
}

// TestRetry_retryIf asserts [roundtripware.RetryWithRetryIf] and, by default,
// [retry.Unrecoverable] stop the retries.
func TestRetry_retryIf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts []roundtripware.RetryOption
		err  error
	}{
		{name: "default", err: retry.Unrecoverable(errors.New("failed"))},
		{name: "nil", opts: []roundtripware.RetryOption{roundtripware.RetryWithRetryIf(nil)}, err: retry.Unrecoverable(errors.New("failed"))},
		{name: "custom", opts: []roundtripware.RetryOption{roundtripware.RetryWithRetryIf(func(error) bool { return false })}, err: errors.New("failed")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var attempts int

			handler := roundtripware.Retry(tt.opts...)(zaptest.NewLogger(t), func(*http.Request) (*http.Response, error) {
				attempts++
				return nil, tt.err
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost", nil)
			require.NoError(t, err)

			_, err = handler(req) //nolint:bodyclose
			require.ErrorContains(t, err, "failed")
			assert.Equal(t, 1, attempts)
		})
	}
}

// TestRetry_concurrent asserts concurrent requests share no state.
func TestRetry_concurrent(t *testing.T) {
	t.Parallel()

	svr, _ := newRetryServer(t, 10)
	client := newRetryClient(t,
		roundtripware.RetryWithAttempts(20),
		roundtripware.RetryWithDelay(time.Millisecond),
		roundtripware.RetryWithMaxDelay(time.Millisecond),
		roundtripware.RetryWithContext(t.Context()),
	)

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			assert.NoError(t, doRetry(t.Context(), client, svr.URL, strings.NewReader("payload")))
		})
	}

	wg.Wait()
}

// doRetry sends body to url and discards the response.
func doRetry(ctx context.Context, client *http.Client, url string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, body)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return err
	}

	_, _ = io.Copy(io.Discard, resp.Body)

	return resp.Body.Close()
}
