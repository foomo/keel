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

	for name, value := range map[string]any{
		"error": errors.New("boom"),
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
			require.NoError(t, err)
			assert.Nil(t, resp)
			assert.Equal(t, 1, logs.Len())
		})
	}
}

// TestRecover_client asserts that callers of an [http.Client] get an error for a
// recovered request and never a nil response without one.
func TestRecover_client(t *testing.T) {
	t.Parallel()

	parent := roundtripware.RoundTripperFunc(func(*http.Request) (*http.Response, error) {
		panic("boom")
	})
	client := &http.Client{
		Transport: roundtripware.NewRoundTripper(zaptest.NewLogger(t), parent, roundtripware.Recover()),
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://example.com", nil)
	require.NoError(t, err)

	resp, err := client.Do(req) //nolint:bodyclose // no response
	require.Error(t, err)
	assert.Nil(t, resp)
}
