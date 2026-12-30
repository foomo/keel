package httputils_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	keelhttp "github.com/foomo/keel/net/http"
	httputils "github.com/foomo/keel/utils/net/http"
)

func TestGetRequestHost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		target    string
		forwarded string
		host      string
		domain    string
	}{
		{name: "host header", target: "/", host: "host.com:8080", domain: "host.com"},
		{name: "absolute url", target: "http://url.com:9090/", host: "url.com:9090", domain: "url.com"},
		{name: "forwarded", target: "/", forwarded: "forwarded.com:7070", host: "forwarded.com:7070", domain: "forwarded.com"},
		{name: "first forwarded", target: "/", forwarded: "first.com:7070, proxy.local", host: "first.com:7070", domain: "first.com"},
		{name: "first forwarded without space", target: "/", forwarded: "first.com,proxy.local", host: "first.com", domain: "first.com"},
		{name: "empty first forwarded", target: "/", forwarded: ", proxy.local", host: "host.com:8080", domain: "host.com"},
		{name: "forwarded over absolute url", target: "http://url.com/", forwarded: "forwarded.com", host: "forwarded.com", domain: "forwarded.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil)
			r.Host = "host.com:8080"

			if tt.forwarded != "" {
				r.Header.Set(keelhttp.HeaderXForwardedHost, tt.forwarded)
			}

			assert.Equal(t, tt.host, httputils.GetRequestHost(r))
			assert.Equal(t, tt.domain, httputils.GetRequestDomain(r))
		})
	}
}

func TestGetRemoteAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		header     map[string]string
		remoteAddr string
		expected   string
	}{
		{name: "ipv4", remoteAddr: "192.0.2.1:1234", expected: "192.0.2.1"},
		{name: "ipv6", remoteAddr: "[2001:db8::1]:1234", expected: "2001:db8::1"},
		{name: "without port", remoteAddr: "192.0.2.1", expected: "192.0.2.1"},
		{
			name: "real ip first",
			header: map[string]string{
				keelhttp.HeaderXRealIP:       "198.51.100.1",
				keelhttp.HeaderTrueClientIP:  "198.51.100.2",
				keelhttp.HeaderXForwardedFor: "198.51.100.3",
			},
			remoteAddr: "192.0.2.1:1234",
			expected:   "198.51.100.1",
		},
		{
			name: "true client ip second",
			header: map[string]string{
				keelhttp.HeaderTrueClientIP:  "198.51.100.2",
				keelhttp.HeaderXForwardedFor: "198.51.100.3",
			},
			remoteAddr: "192.0.2.1:1234",
			expected:   "198.51.100.2",
		},
		{
			name:       "single forwarded for",
			header:     map[string]string{keelhttp.HeaderXForwardedFor: "2001:db8::3"},
			remoteAddr: "192.0.2.1:1234",
			expected:   "2001:db8::3",
		},
		{
			name:       "first forwarded for",
			header:     map[string]string{keelhttp.HeaderXForwardedFor: "198.51.100.3, 10.0.0.1, 10.0.0.2"},
			remoteAddr: "192.0.2.1:1234",
			expected:   "198.51.100.3",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.RemoteAddr = tt.remoteAddr

			for key, value := range tt.header {
				r.Header.Set(key, value)
			}

			assert.Equal(t, tt.expected, httputils.GetRemoteAddr(r))
		})
	}
}
