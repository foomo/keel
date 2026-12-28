package roundtripware_test

import (
	"net/http"
	"testing"

	"github.com/foomo/keel/net/http/roundtripware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// TestDump_noBody asserts a request with a Content-Type but no body is passed
// on unchanged.
func TestDump_noBody(t *testing.T) {
	t.Parallel()

	rt := roundtripware.NewRoundTripper(zaptest.NewLogger(t), roundtripware.RoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		assert.Nil(t, r.Body)

		return &http.Response{
			StatusCode: http.StatusNoContent,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       http.NoBody,
		}, nil
	}), roundtripware.Dump())

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://localhost", nil)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp, err := rt.RoundTrip(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}
