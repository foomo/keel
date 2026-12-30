package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	keelhttpcontext "github.com/foomo/keel/net/http/context"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func ExampleRequestID() {
	handler := middleware.RequestID(
		middleware.RequestIDWithSetResponseHeader(true),
		middleware.RequestIDWithGenerator(func() string {
			return "my-custom-request-id"
		}),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("request:", r.Header.Get(keelhttp.HeaderXRequestID))
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	fmt.Println("response:", w.Header().Get(keelhttp.HeaderXRequestID))
	// Output:
	// request: my-custom-request-id
	// response: my-custom-request-id
}

func TestRequestID(t *testing.T) {
	t.Parallel()

	mw := middleware.RequestID(
		middleware.RequestIDWithRequestHeader("X-Custom"),
		middleware.RequestIDWithGenerator(func() string { return "generated" }),
	)

	tests := []struct {
		name    string
		headers map[string]string
		want    string
	}{
		{name: "default header first", headers: map[string]string{"X-Request-Id": "a", "Cf-Ray": "b", "X-Custom": "c"}, want: "a"},
		{name: "cloudflare second", headers: map[string]string{"Cf-Ray": "b", "X-Custom": "c"}, want: "b"},
		{name: "custom last", headers: map[string]string{"X-Custom": "c"}, want: "c"},
		{name: "generated", want: "generated"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			for key, value := range tt.headers {
				r.Header.Set(key, value)
			}

			rec := httptest.NewRecorder()
			seen := serve(mw, rec, r)
			require.NotNil(t, seen)

			id, _ := keelhttpcontext.GetRequestID(seen.Context())
			assert.Equal(t, tt.want, id)
			assert.Equal(t, tt.want, seen.Header.Get(keelhttp.HeaderXRequestID))
			assert.Equal(t, tt.want, rec.Header().Get(keelhttp.HeaderXRequestID))
		})
	}
}

func TestRequestID_unique(t *testing.T) {
	t.Parallel()

	ids := map[string]bool{}

	for range 2 {
		rec := httptest.NewRecorder()
		serve(middleware.RequestID(), rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

		id := rec.Header().Get(keelhttp.HeaderXRequestID)
		assert.NotEmpty(t, id)

		ids[id] = true
	}

	assert.Len(t, ids, 2)
}

func TestRequestID_existingResponseHeader(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	rec.Header().Set(keelhttp.HeaderXRequestID, "existing")
	serve(middleware.RequestID(), rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	assert.Equal(t, []string{"existing"}, rec.Header().Values(keelhttp.HeaderXRequestID))
}

func TestRequestID_disabled(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	seen := serve(middleware.RequestID(
		middleware.RequestIDWithSetRequestHeader(false),
		middleware.RequestIDWithSetResponseHeader(false),
		middleware.RequestIDWithSetContext(false),
	), rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
	require.NotNil(t, seen)

	_, ok := keelhttpcontext.GetRequestID(seen.Context())
	assert.False(t, ok)
	assert.Empty(t, seen.Header.Get(keelhttp.HeaderXRequestID))
	assert.Empty(t, rec.Header().Get(keelhttp.HeaderXRequestID))
}
