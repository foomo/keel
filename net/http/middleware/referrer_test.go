package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttpcontext "github.com/foomo/keel/net/http/context"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReferer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		opts    []middleware.RefererOption
		headers map[string]string
		want    string // empty if the context holds no referer
	}{
		{name: "x-referer first", headers: map[string]string{"X-Referer": "a", "Referer": "b"}, want: "a"},
		{name: "referer second", headers: map[string]string{"Referer": "b"}, want: "b"},
		{
			name:    "custom last",
			opts:    []middleware.RefererOption{middleware.RefererWithRequestHeader("X-Custom")},
			headers: map[string]string{"X-Custom": "c"},
			want:    "c",
		},
		{name: "none"},
		{
			name:    "disabled",
			opts:    []middleware.RefererOption{middleware.RefererWithSetContext(false)},
			headers: map[string]string{"Referer": "b"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			for key, value := range tt.headers {
				r.Header.Set(key, value)
			}

			seen := serve(middleware.Referer(tt.opts...), httptest.NewRecorder(), r)
			require.NotNil(t, seen)

			got, ok := keelhttpcontext.GetReferer(seen.Context())
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want != "", ok)
		})
	}
}
