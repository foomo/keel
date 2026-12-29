package roundtripware_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"

	keelhttp "github.com/foomo/keel/net/http"
	keelhttpcontext "github.com/foomo/keel/net/http/context"
	"github.com/foomo/keel/net/http/roundtripware"
)

func TestTrackingID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     []roundtripware.TrackingIDOption
		context  string
		header   http.Header
		expected http.Header
	}{
		{
			name:     "from context",
			context:  "context",
			expected: http.Header{http.CanonicalHeaderKey(keelhttp.HeaderXTrackingID): {"context"}},
		},
		{
			name:     "existing header",
			context:  "context",
			header:   http.Header{http.CanonicalHeaderKey(keelhttp.HeaderXTrackingID): {"header"}},
			expected: http.Header{http.CanonicalHeaderKey(keelhttp.HeaderXTrackingID): {"header"}},
		},
		{
			name:     "custom header",
			opts:     []roundtripware.TrackingIDOption{roundtripware.TrackingIDWithHeader("X-Custom")},
			context:  "context",
			expected: http.Header{"X-Custom": {"context"}},
		},
		{
			name:     "not in context",
			expected: http.Header{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			if tt.context != "" {
				ctx = keelhttpcontext.SetTrackingID(ctx, tt.context)
			}

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com", nil)
			require.NoError(t, err)

			if tt.header != nil {
				req.Header = tt.header
			}

			var sent http.Header

			handler := roundtripware.TrackingID(tt.opts...)(zaptest.NewLogger(t), func(r *http.Request) (*http.Response, error) {
				sent = r.Header.Clone()
				return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
			})

			resp, err := handler(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			assert.Equal(t, tt.expected, sent)
		})
	}
}
