package roundtripware_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
	"go.uber.org/zap/zaptest/observer"

	"github.com/foomo/keel/net/http/roundtripware"
)

func TestRecover(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	for name, value := range map[string]any{
		"error": boom,
		"value": "boom",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zap.ErrorLevel)
			handler := roundtripware.Recover()(zap.New(core), func(*http.Request) (*http.Response, error) {
				panic(value)
			})

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
			require.NoError(t, err)

			resp, err := handler(req) //nolint:bodyclose // no response
			require.EqualError(t, err, "recovered from panic: boom")
			assert.Equal(t, value == any(boom), errors.Is(err, boom), "a panicked error must be wrapped")
			assert.Nil(t, resp)
			assert.Equal(t, 1, logs.Len())
		})
	}
}

// TestRecover_outer asserts that RoundTripwares around Recover, which read the
// response if there is no error, do not panic on a recovered request.
func TestRecover_outer(t *testing.T) {
	t.Parallel()

	for name, outer := range map[string]roundtripware.RoundTripware{
		"none":  nil,
		"gzip":  roundtripware.GZip(),
		"retry": roundtripware.Retry(roundtripware.RetryWithAttempts(2), roundtripware.RetryWithDelay(0)),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			parent := roundtripware.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
				panic("boom")
			})

			roundTripwares := []roundtripware.RoundTripware{roundtripware.Recover()}
			if outer != nil {
				roundTripwares = append(roundTripwares, outer)
			}

			client := &http.Client{
				Transport: roundtripware.NewRoundTripper(zaptest.NewLogger(t), parent, roundTripwares...),
			}

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
			require.NoError(t, err)

			resp, err := client.Do(req) //nolint:bodyclose // no response
			require.ErrorContains(t, err, "recovered from panic: boom")
			assert.Nil(t, resp)
		})
	}
}
