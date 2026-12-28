package middleware_test

import (
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/foomo/keel/jwt"
	"github.com/foomo/keel/net/http/middleware"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestJWT_defaults(t *testing.T) {
	t.Parallel()

	newJWT := func() *jwt.JWT {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		require.NoError(t, err)

		return jwt.New(jwt.NewKey("test", &key.PublicKey, key))
	}

	sign := func(j *jwt.JWT, lifetime time.Duration) string {
		token, err := j.GetSignedToken(gojwt.RegisteredClaims{
			ExpiresAt: gojwt.NewNumericDate(time.Now().Add(lifetime)),
		})
		require.NoError(t, err)

		return token
	}

	inst := newJWT()

	tests := []struct {
		name  string
		token string
		want  int
	}{
		{name: "missing", token: "", want: http.StatusOK},
		{name: "valid", token: sign(inst, time.Hour), want: http.StatusOK},
		{name: "expired", token: sign(inst, -time.Hour), want: http.StatusUnauthorized},
		{name: "foreign key", token: sign(newJWT(), time.Hour), want: http.StatusUnauthorized},
		{name: "malformed", token: "malformed", want: http.StatusUnauthorized},
	}

	handler := middleware.JWT(inst, "claims")(zap.NewNop(), "test", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			assert.Equal(t, tt.want, rec.Code)
		})
	}
}
