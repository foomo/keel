package middleware_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/foomo/keel/jwt"
	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/cookie"
	"github.com/foomo/keel/net/http/middleware"
	httputils "github.com/foomo/keel/utils/net/http"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func ExampleJWT() {
	type (
		contextKey   struct{}
		customClaims struct {
			gojwt.RegisteredClaims

			Name string `json:"name"`
		}
	)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	jwtInst := jwt.New(jwt.NewKey("demo", &key.PublicKey, key))

	handler := middleware.JWT(jwtInst, contextKey{},
		// answer requests without a token with 400
		middleware.JWTWithMissingTokenHandler(middleware.RequiredJWTMissingTokenHandler),
		middleware.JWTWithClaimsProvider(func() gojwt.Claims {
			return &customClaims{}
		}),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if claims, ok := r.Context().Value(contextKey{}).(*customClaims); ok {
			fmt.Println("hello", claims.Name)
		}
	}))

	token, err := jwtInst.GetSignedToken(customClaims{
		RegisteredClaims: jwt.NewRegisteredClaims(),
		Name:             "gopher",
	})
	if err != nil {
		panic(err)
	}

	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+token)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	fmt.Println(w.Code)

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))
	fmt.Println(w.Code)

	// Output:
	// hello gopher
	// 200
	// 400
}

func ExampleJWT_cookie() {
	type contextKey struct{}

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	jwtInst := jwt.New(jwt.NewKey("demo", &key.PublicKey, key))
	jwtCookie := cookie.New("demo")

	handler := middleware.JWT(jwtInst, contextKey{},
		middleware.JWTWithTokenProvider(middleware.CookieTokenProvider("demo")),
		// create the cookie if it is missing
		middleware.JWTWithMissingTokenHandler(func(l *zap.Logger, w http.ResponseWriter, r *http.Request) (gojwt.Claims, bool) {
			claims := jwt.NewRegisteredClaims()
			claims.Subject = "guest"

			token, err := jwtInst.GetSignedToken(claims)
			if err != nil {
				httputils.InternalServerError(l, w, r, err)
				return nil, false
			}

			if _, err := jwtCookie.Set(w, r, token); err != nil {
				httputils.InternalServerError(l, w, r, err)
				return nil, false
			}

			return &claims, true
		}),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if claims, ok := r.Context().Value(contextKey{}).(*gojwt.RegisteredClaims); ok {
			fmt.Println("hello", claims.Subject)
		}
	}))

	// the first request has no cookie
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	cookies := w.Result().Cookies()
	fmt.Println("cookies set:", len(cookies))

	// the second request sends the cookie
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	r.AddCookie(cookies[0])

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	fmt.Println("cookies set:", len(w.Result().Cookies()))

	// Output:
	// hello guest
	// cookies set: 1
	// hello guest
	// cookies set: 0
}

type claimsKey struct{}

func newJWT(t *testing.T) *jwt.JWT {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	return jwt.New(jwt.NewKey("test", &key.PublicKey, key))
}

func sign(t *testing.T, j *jwt.JWT, lifetime time.Duration) string {
	t.Helper()

	token, err := j.GetSignedToken(gojwt.RegisteredClaims{
		Subject:   "alice",
		ExpiresAt: gojwt.NewNumericDate(time.Now().Add(lifetime)),
	})
	require.NoError(t, err)

	return token
}

func TestJWT_defaults(t *testing.T) {
	t.Parallel()

	inst := newJWT(t)

	tests := []struct {
		name  string
		token string
		want  int
	}{
		{name: "missing", token: "", want: http.StatusOK},
		{name: "valid", token: sign(t, inst, time.Hour), want: http.StatusOK},
		{name: "expired", token: sign(t, inst, -time.Hour), want: http.StatusUnauthorized},
		{name: "foreign key", token: sign(t, newJWT(t), time.Hour), want: http.StatusUnauthorized},
		{name: "malformed", token: "malformed", want: http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.token != "" {
				req.Header.Set("Authorization", "Bearer "+tt.token)
			}

			rec := httptest.NewRecorder()
			seen := serve(middleware.JWT(inst, "claims"), rec, req)

			assert.Equal(t, tt.want, rec.Code)
			assert.Equal(t, tt.want == http.StatusOK, seen != nil, "next called")
		})
	}
}

func TestJWT_claims(t *testing.T) {
	t.Parallel()

	inst := newJWT(t)
	bearer := "Bearer " + sign(t, inst, time.Hour)

	newRequest := func(ctx context.Context, authorization string) *http.Request {
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		if authorization != "" {
			r.Header.Set(keelhttp.HeaderAuthorization, authorization)
		}

		return r
	}

	t.Run("stored in context", func(t *testing.T) {
		t.Parallel()

		seen := serve(middleware.JWT(inst, claimsKey{}), httptest.NewRecorder(), newRequest(t.Context(), bearer))
		require.NotNil(t, seen)

		claims, ok := seen.Context().Value(claimsKey{}).(*gojwt.RegisteredClaims)
		require.True(t, ok)
		assert.Equal(t, "alice", claims.Subject)
	})

	t.Run("rejected by claims handler", func(t *testing.T) {
		t.Parallel()

		var subject string

		rec := httptest.NewRecorder()
		seen := serve(middleware.JWT(inst, claimsKey{}, middleware.JWTWithClaimsHandler(
			func(_ *zap.Logger, w http.ResponseWriter, _ *http.Request, claims gojwt.Claims) bool {
				subject, _ = claims.GetSubject()

				w.WriteHeader(http.StatusForbidden)

				return false
			},
		)), rec, newRequest(t.Context(), bearer))

		assert.Nil(t, seen)
		assert.Equal(t, http.StatusForbidden, rec.Code)
		assert.Equal(t, "alice", subject)
	})

	t.Run("provided for missing token", func(t *testing.T) {
		t.Parallel()

		guest := &gojwt.RegisteredClaims{Subject: "guest"}
		seen := serve(middleware.JWT(inst, claimsKey{}, middleware.JWTWithMissingTokenHandler(
			func(*zap.Logger, http.ResponseWriter, *http.Request) (gojwt.Claims, bool) {
				return guest, true
			},
		)), httptest.NewRecorder(), newRequest(t.Context(), ""))
		require.NotNil(t, seen)
		assert.Same(t, guest, seen.Context().Value(claimsKey{}))
	})

	t.Run("already in context", func(t *testing.T) {
		t.Parallel()

		existing := &gojwt.RegisteredClaims{Subject: "existing"}
		ctx := context.WithValue(t.Context(), claimsKey{}, existing)

		// the token is not looked at, so a malformed one does not matter
		seen := serve(middleware.JWT(inst, claimsKey{}), httptest.NewRecorder(), newRequest(ctx, "Bearer malformed"))
		require.NotNil(t, seen)
		assert.Same(t, existing, seen.Context().Value(claimsKey{}))
	})

	t.Run("set context disabled", func(t *testing.T) {
		t.Parallel()

		for _, authorization := range []string{bearer, "Bearer malformed"} {
			seen := serve(middleware.JWT(inst, claimsKey{}, middleware.JWTWithSetContext(false)),
				httptest.NewRecorder(), newRequest(t.Context(), authorization))
			require.NotNil(t, seen)
			assert.Nil(t, seen.Context().Value(claimsKey{}))
		}
	})
}

func TestJWT_badRequest(t *testing.T) {
	t.Parallel()

	mw := middleware.JWT(newJWT(t), claimsKey{},
		middleware.JWTWithMissingTokenHandler(middleware.RequiredJWTMissingTokenHandler),
	)

	for name, authorization := range map[string]string{
		"required token missing": "",
		"token provider fails":   "Basic secret",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			r.Header.Set(keelhttp.HeaderAuthorization, authorization)

			rec := httptest.NewRecorder()
			assert.Nil(t, serve(mw, rec, r))
			assert.Equal(t, http.StatusBadRequest, rec.Code)
		})
	}
}
