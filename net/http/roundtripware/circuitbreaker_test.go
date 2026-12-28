package roundtripware_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/roundtripware"
	"github.com/sony/gobreaker"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

var cbSettings = &roundtripware.CircuitBreakerSettings{
	// Name is the name of the CircuitBreaker.
	Name: "circuit breaker test",
	// MaxRequests is the maximum number of requests allowed to pass through
	// when the CircuitBreaker is half-open.
	// If MaxRequests is 0, the CircuitBreaker allows only 1 request.
	MaxRequests: 2,
	// Interval is the cyclic period of the closed state
	// for the CircuitBreaker to clear the internal Counts.
	// If Interval is less than or equal to 0, the CircuitBreaker doesn't clear internal Counts during the closed state.
	// Interval : time.Second, - ignore interval for most of the tests to keep them more reliable
	// Timeout is the period of the open state,
	// after which the state of the CircuitBreaker becomes half-open.
	// If Timeout is less than or equal to 0, the timeout value of the CircuitBreaker is set to 60 seconds.
	Timeout: time.Millisecond * 100,
	// ReadyToTrip is called with a copy of Counts whenever a request fails in the closed state.
	// If ReadyToTrip returns true, the CircuitBreaker will be placed into the open state.
	// If ReadyToTrip is nil, default ReadyToTrip is used.
	// Default ReadyToTrip returns true when the number of consecutive failures is more than 5.
	ReadyToTrip: func(counts gobreaker.Counts) bool {
		return counts.ConsecutiveFailures > 3
	},
	OnStateChange: func(name string, from gobreaker.State, to gobreaker.State) {
		_, _ = fmt.Printf("\n\nstate changed from %s to %s\n\n", from, to)
	},
}

func TestCircuitBreaker(t *testing.T) {
	t.Parallel()

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	i := 0

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i++
		if i < 5 {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings,
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						if resp.StatusCode >= http.StatusInternalServerError {
							return errors.New("invalid status code")
						}

						return nil
					}, false, false,
				),
			),
		),
	)

	{
		client := keelhttp.NewInternalHTTPClient(
			keelhttp.HTTPClientWithRoundTripware(l,
				roundtripware.CircuitBreaker(
					&roundtripware.CircuitBreakerSettings{
						Name:        "my little circuit breaker™",
						MaxRequests: 1,
						Interval:    time.Minute,
						Timeout:     30 * time.Second,
						ReadyToTrip: func(counts gobreaker.Counts) bool {
							return counts.ConsecutiveFailures > 3
						},
					},
				),
			),
		)

		_ = client
	}

	// do requests to trigger the circuit breaker
	for i := 0; i <= 3; i++ {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}

		require.NotErrorIs(t, err, roundtripware.ErrCircuitBreaker)
	}

	// circuit breaker should now be triggered
	// this should result in a circuit breaker error
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, roundtripware.ErrCircuitBreaker)

	// wait for the timeout to hit
	time.Sleep(time.Millisecond * 100)

	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
	require.NoError(t, err)

	resp, err = client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.NoError(t, err)
}

func TestCircuitBreakerCopyBodies(t *testing.T) {
	t.Parallel()

	requestData := "some request"
	responseData := "some response"

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if assert.NoError(t, err) && assert.Equal(t, string(data), requestData) {
			_, err = w.Write([]byte(responseData))
			assert.NoError(t, err)
		}
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings,
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						// read the bodies
						_, errRead := io.ReadAll(req.Body)
						require.NoError(t, errRead)

						_, errRead = io.ReadAll(resp.Body)
						require.NoError(t, errRead)

						// also try to close one of the bodies (should also be handled by the RoundTripware)
						_ = req.Body.Close()

						return err
					}, true, true,
				),
			),
		),
	)

	// do requests to trigger the circuit breaker
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, strings.NewReader(requestData))
	require.NoError(t, err)

	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.NoError(t, err)
	// make sure the correct data is returned
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, string(data), responseData)
}

func TestCircuitBreakerReadFromNotCopiedBodies(t *testing.T) {
	t.Parallel()

	requestData := "some request"
	responseData := "some response"

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		if assert.NoError(t, err) && assert.Equal(t, string(data), requestData) {
			_, err = w.Write([]byte(responseData))
			assert.NoError(t, err)
		}
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings,
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						// read the bodies
						_, errRead := io.ReadAll(req.Body)
						if errRead != nil {
							return errRead
						}

						return err
					}, false, true,
				),
			),
		),
	)

	// do requests to trigger the circuit breaker
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, strings.NewReader(requestData))
	require.NoError(t, err)

	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.Error(t, err)
	require.ErrorIs(t, err, roundtripware.ErrReadFromActualBody)

	// same thing for the response
	client = keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings,
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						// read the bodies
						_, errRead := io.ReadAll(resp.Body)
						if errRead != nil {
							return errRead
						}

						return err
					}, true, false,
				),
			),
		),
	)

	// do requests to trigger the circuit breaker
	req, err = http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, strings.NewReader(requestData))
	require.NoError(t, err)

	resp, err = client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.Error(t, err)
	require.ErrorIs(t, err, roundtripware.ErrReadFromActualBody)
}

func TestCircuitBreakerInterval(t *testing.T) {
	t.Parallel()

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// always return an invalid status code
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(&roundtripware.CircuitBreakerSettings{
				Name:        cbSettings.Name,
				MaxRequests: cbSettings.MaxRequests,
				Interval:    time.Second,
				Timeout:     time.Millisecond * 100,
				ReadyToTrip: func(counts gobreaker.Counts) bool {
					return counts.ConsecutiveFailures > 3
				},
			},
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						if resp.StatusCode >= http.StatusInternalServerError {
							return errors.New("invalid status code")
						}

						return nil
					}, false, false,
				),
			),
		),
	)

	// send exactly 3 requests (lower than the maximum amount of allowed consecutive failures)
	for range 3 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}

		require.NotErrorIs(t, err, roundtripware.ErrCircuitBreaker)
	}

	// wait for the interval time
	time.Sleep(time.Second)

	// now we should be able to send 3 more requests without triggering the circuit breaker (last request should finally
	// trigger the circuit breaker, but the error will not yet be a circuitbreaker error)
	for range 4 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}

		require.NotErrorIs(t, err, roundtripware.ErrCircuitBreaker)
	}

	// this request should now finally trigger the circuit breaker
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, roundtripware.ErrCircuitBreaker)
}

func TestCircuitBreakerIgnore(t *testing.T) {
	t.Parallel()

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// always return an invalid status code
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings,
				roundtripware.CircuitBreakerWithIsSuccessful(
					func(err error, req *http.Request, resp *http.Response) error {
						if req.Method == http.MethodGet {
							return roundtripware.ErrIgnoreSuccessfulness
						}

						if resp.StatusCode >= http.StatusInternalServerError {
							return errors.New("invalid status code")
						}

						return nil
					}, false, false,
				),
			),
		),
	)

	// send 4 requests (higher than the maximum amount of allowed consecutive failures), but they are ignored
	// -> circuit breaker should remain open
	for range 4 {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}

		require.NotErrorIs(t, err, roundtripware.ErrCircuitBreaker)
		require.NoError(t, err)
		require.NotNil(t, resp)
	}
}

func TestCircuitBreakerTimeout(t *testing.T) {
	t.Parallel()

	// create logger
	l := zaptest.NewLogger(t)

	// create http server with handler
	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(250 * time.Millisecond)
	}))
	defer svr.Close()

	// create http client
	client := keelhttp.NewInternalHTTPClient(
		keelhttp.HTTPClientWithRoundTripware(l,
			roundtripware.CircuitBreaker(cbSettings),
		),
	)

	// send 4 requests (more than the maximum amount of allowed consecutive failures)
	// -> circuit breaker should change to open state
	for range 4 {
		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, svr.URL, nil)
		require.NoError(t, err)

		resp, err := client.Do(req)
		if resp != nil {
			_ = resp.Body.Close()
		}

		require.NotErrorIs(t, err, roundtripware.ErrCircuitBreaker)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		cancel()
	}

	// send another request with a bigger timeout
	// this should be blocked by the circuit breaker though
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, svr.URL, nil)
	require.NoError(t, err)

	resp, err := client.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}

	require.ErrorIs(t, err, roundtripware.ErrCircuitBreaker)
}

// TestCircuitBreakerHalfOpenWithoutResult asserts the circuit breaker recovers
// if the request sent in the half-open state is ignored or panics.
func TestCircuitBreakerHalfOpenWithoutResult(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"ignore", "panic"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			const timeout = 50 * time.Millisecond

			current := "fail"

			rt := roundtripware.NewRoundTripper(zaptest.NewLogger(t),
				roundtripware.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
					switch current {
					case "fail":
						return nil, errors.New("fail")
					case "panic":
						panic("boom")
					default:
						return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: http.NoBody}, nil
					}
				}),
				roundtripware.CircuitBreaker(
					&roundtripware.CircuitBreakerSettings{
						Timeout:     timeout,
						ReadyToTrip: func(gobreaker.Counts) bool { return true },
					},
					roundtripware.CircuitBreakerWithIsSuccessful(func(err error, _ *http.Request, _ *http.Response) error {
						if current == "ignore" {
							return roundtripware.ErrIgnoreSuccessfulness
						}

						return err
					}, false, false),
				),
			)

			do := func() error {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost", nil)
				require.NoError(t, err)

				resp, err := rt.RoundTrip(req)
				if resp != nil {
					require.NoError(t, resp.Body.Close())
				}

				return err
			}

			// trip the circuit breaker
			require.Error(t, do())
			require.ErrorIs(t, do(), roundtripware.ErrCircuitBreaker)
			time.Sleep(2 * timeout)

			// half-open request without a result
			current = mode
			if mode == "panic" {
				require.Panics(t, func() { _ = do() })
			} else {
				require.NoError(t, do())
			}

			current = "ok"

			require.ErrorIs(t, do(), roundtripware.ErrCircuitBreaker)
			time.Sleep(2 * timeout)
			require.NoError(t, do())
		})
	}
}

// TestCircuitBreakerBrokenResponse asserts responses whose body cannot be read count
// as failures, unless the callback ignores the error.
func TestCircuitBreakerBrokenResponse(t *testing.T) {
	t.Parallel()

	const attempts = 5

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// announce more than is sent, so the server drops the connection
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("partial"))
	}))
	defer svr.Close()

	for name, tt := range map[string]struct {
		result func(err error) error
		want   error
	}{
		"failure": {
			result: func(err error) error { return err },
			want:   roundtripware.ErrCircuitBreaker,
		},
		"ignored": {
			result: func(error) error { return roundtripware.ErrIgnoreSuccessfulness },
			want:   io.ErrUnexpectedEOF,
		},
	} {
		t.Run(name, func(t *testing.T) {
			client := keelhttp.NewInternalHTTPClient(keelhttp.HTTPClientWithRoundTripware(zaptest.NewLogger(t),
				roundtripware.CircuitBreaker(
					&roundtripware.CircuitBreakerSettings{
						Timeout:     time.Minute,
						ReadyToTrip: func(counts gobreaker.Counts) bool { return counts.ConsecutiveFailures >= attempts },
					},
					roundtripware.CircuitBreakerWithIsSuccessful(func(err error, _ *http.Request, _ *http.Response) error {
						return tt.result(err)
					}, false, true),
				),
			))

			do := func() error {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL, nil)
				require.NoError(t, err)

				resp, err := client.Do(req)
				if resp != nil {
					require.NoError(t, resp.Body.Close())
				}

				return err
			}

			for range attempts {
				require.ErrorIs(t, do(), io.ErrUnexpectedEOF)
			}

			require.ErrorIs(t, do(), tt.want)
		})
	}
}
