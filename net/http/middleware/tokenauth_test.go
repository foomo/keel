package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
)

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
