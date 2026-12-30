package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func ExampleTokenAuth() {
	handler := middleware.TokenAuth("some-random-token",
		middleware.TokenAuthWithTokenProvider(middleware.HeaderTokenProvider(
			middleware.HeaderTokenProviderWithHeader("X-Authorization"),
			middleware.HeaderTokenProviderWithPrefix("Custom "),
		)),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	for _, value := range []string{"Custom some-random-token", "Custom wrong"} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		r.Header.Set("X-Authorization", value)

		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)

		fmt.Println(w.Code)
	}

	// Output:
	// 200
	// 401
}

func ExampleTokenAuth_cookie() {
	handler := middleware.TokenAuth("some-random-token",
		middleware.TokenAuthWithTokenProvider(middleware.CookieTokenProvider("keel-token")),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: "keel-token", Value: "some-random-token"})

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)

	fmt.Println(w.Code)
	// Output: 200
}

func TestTokenAuth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		token  string
		header string
		want   int
	}{
		{name: "valid", token: "secret", header: "Bearer secret", want: http.StatusOK},
		{name: "wrong", token: "secret", header: "Bearer wrong", want: http.StatusUnauthorized},
		{name: "beginning of token", token: "secret", header: "Bearer sec", want: http.StatusUnauthorized},
		{name: "missing", token: "secret", want: http.StatusUnauthorized},
		{name: "malformed prefix", token: "secret", header: "Basic secret", want: http.StatusUnauthorized},
		{name: "without prefix", token: "secret", header: "secret", want: http.StatusUnauthorized},
		// an unset token must not open the service
		{name: "empty configured and missing", want: http.StatusUnauthorized},
		{name: "empty configured and empty", header: "Bearer ", want: http.StatusUnauthorized},
		{name: "empty configured and any", header: "Bearer secret", want: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.header != "" {
				r.Header.Set(keelhttp.HeaderAuthorization, tt.header)
			}

			rec := httptest.NewRecorder()
			seen := serve(middleware.TokenAuth(tt.token), rec, r)

			assert.Equal(t, tt.want, rec.Code)
			assert.Equal(t, tt.want == http.StatusOK, seen != nil, "next called")
		})
	}
}
