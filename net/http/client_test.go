package http_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	keelhttp "github.com/foomo/keel/net/http"
)

func TestHTTPClientWithoutCrossHostRedirects(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		limit    int
		requests int32
		status   int
		body     string
	}{
		{name: "same host", path: "/same", limit: 5, requests: 2, status: http.StatusOK, body: "target"},
		{name: "other host", path: "/other", limit: 5, requests: 1, status: http.StatusFound, body: "redirect"},
		{name: "other host after same host", path: "/chain", limit: 5, requests: 2, status: http.StatusFound, body: "redirect"},
		{name: "limit", path: "/loop", limit: 3, requests: 3, status: http.StatusFound, body: "redirect"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32

			svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)

				// the same server under another name, so a followed redirect is counted
				other := "http://" + strings.Replace(r.Host, "127.0.0.1", "localhost", 1) + "/target"

				location := map[string]string{
					"/same":  "/target",
					"/other": other,
					"/chain": "/other",
					"/loop":  "/loop",
				}[r.URL.Path]
				if location == "" {
					_, _ = io.WriteString(w, "target")
					return
				}

				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusFound)

				_, _ = io.WriteString(w, "redirect")
			}))
			t.Cleanup(svr.Close)

			client := keelhttp.NewInternalHTTPClient(keelhttp.HTTPClientWithoutCrossHostRedirects(tt.limit))
			t.Cleanup(client.CloseIdleConnections)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, svr.URL+tt.path, nil)
			require.NoError(t, err)

			resp, err := client.Do(req)
			require.NoError(t, err)

			defer resp.Body.Close()

			// the body of the last response is still readable
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)

			assert.Equal(t, tt.status, resp.StatusCode)
			assert.Equal(t, tt.body, string(body))
			assert.Equal(t, tt.requests, requests.Load())
		})
	}
}
