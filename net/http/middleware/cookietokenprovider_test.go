package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
)

func TestCookieTokenProvider(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		token  string
		cookie string
		want   int
	}{
		{name: "valid", token: "secret", cookie: "token=secret", want: http.StatusOK},
		{name: "wrong", token: "secret", cookie: "token=wrong", want: http.StatusUnauthorized},
		{name: "missing", token: "secret", want: http.StatusUnauthorized},
		{name: "other cookie", token: "secret", cookie: "other=secret", want: http.StatusUnauthorized},
		{name: "empty configured and missing", want: http.StatusUnauthorized},
		{name: "empty configured and empty", cookie: "token=", want: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.cookie != "" {
				r.Header.Set(keelhttp.HeaderCookie, tt.cookie)
			}

			rec := httptest.NewRecorder()
			seen := serve(middleware.TokenAuth(tt.token,
				middleware.TokenAuthWithTokenProvider(middleware.CookieTokenProvider("token")),
			), rec, r)

			assert.Equal(t, tt.want, rec.Code)
			assert.Equal(t, tt.want == http.StatusOK, seen != nil, "next called")
		})
	}
}
