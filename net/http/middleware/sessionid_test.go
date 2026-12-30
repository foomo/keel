package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/cookie"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func ExampleSessionID() {
	handler := middleware.SessionID(
		// set the cookie if the request has no session ID
		middleware.SessionIDWithSetCookie(true),
		middleware.SessionIDWithCookie(cookie.New("session",
			cookie.WithDomainProvider(cookie.NewDomainProvider(
				cookie.DomainProviderWithDomains("example.com"),
				cookie.DomainProviderWithMappings(map[string]string{"www.example.com": "example.com"}),
			)),
		)),
		middleware.SessionIDWithGenerator(func() string {
			return "my-session-id"
		}),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Println(middleware.SessionIDFromContext(r.Context()))
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://www.example.com/", nil))

	fmt.Println(w.Header().Get("Set-Cookie"))
	// Output:
	// my-session-id
	// session=my-session-id; Path=/; Domain=example.com; HttpOnly; Secure
}

func TestSessionID(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		header    string
		cookie    string
		setCookie bool
		want      string
	}{
		{name: "header wins over cookie", header: "header", cookie: "cookie", setCookie: true, want: "header"},
		{name: "header only", header: "header", setCookie: true, want: "header"},
		{name: "cookie", cookie: "cookie", setCookie: true, want: "cookie"},
		{name: "cookie without set cookie", cookie: "cookie", want: "cookie"},
		{name: "none without set cookie", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.header != "" {
				r.Header.Set(keelhttp.HeaderXSessionID, tt.header)
			}

			if tt.cookie != "" {
				r.AddCookie(&http.Cookie{Name: middleware.DefaultSessionIDCookieName, Value: tt.cookie})
			}

			rec := httptest.NewRecorder()
			seen := serve(middleware.SessionID(middleware.SessionIDWithSetCookie(tt.setCookie)), rec, r)
			require.NotNil(t, seen)

			assert.Equal(t, tt.want, middleware.SessionIDFromContext(seen.Context()))
			assert.Equal(t, tt.want, seen.Header.Get(keelhttp.HeaderXSessionID))
			assert.Empty(t, rec.Header().Get(keelhttp.HeaderSetCookie))
		})
	}
}

func TestSessionID_generated(t *testing.T) {
	t.Parallel()

	ids := map[string]bool{}

	for range 2 {
		rec := httptest.NewRecorder()
		seen := serve(middleware.SessionID(middleware.SessionIDWithSetCookie(true)), rec,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		require.NotNil(t, seen)

		id := middleware.SessionIDFromContext(seen.Context())
		require.NotEmpty(t, id)
		assert.Equal(t, id, seen.Header.Get(keelhttp.HeaderXSessionID))

		ids[id] = true

		requestCookie, err := seen.Cookie(middleware.DefaultSessionIDCookieName)
		require.NoError(t, err)
		assert.Equal(t, id, requestCookie.Value)

		responseCookie, err := http.ParseSetCookie(rec.Header().Get(keelhttp.HeaderSetCookie))
		require.NoError(t, err)
		assert.Equal(t, middleware.DefaultSessionIDCookieName, responseCookie.Name)
		assert.Equal(t, id, responseCookie.Value)
		assert.True(t, responseCookie.Secure)
		assert.True(t, responseCookie.HttpOnly)
	}

	assert.Len(t, ids, 2)
}

// TestSessionID_emptyCookie asserts an empty cookie is replaced, also for handlers
// that read the cookie of the request, and other cookies are kept.
func TestSessionID_emptyCookie(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	// Go does not parse the value of b
	r.Header.Set(keelhttp.HeaderCookie, "a=1; "+middleware.DefaultSessionIDCookieName+"=; b={\"c\":2}")

	rec := httptest.NewRecorder()
	seen := serve(middleware.SessionID(
		middleware.SessionIDWithSetCookie(true),
		middleware.SessionIDWithGenerator(func() string { return "generated" }),
	), rec, r)
	require.NotNil(t, seen)

	assert.Equal(t, "generated", middleware.SessionIDFromContext(seen.Context()))
	assert.Equal(t, "generated", seen.Header.Get(keelhttp.HeaderXSessionID))
	assert.Equal(t, "a=1; b={\"c\":2}; "+middleware.DefaultSessionIDCookieName+"=generated", seen.Header.Get(keelhttp.HeaderCookie))
	assert.Contains(t, rec.Header().Get(keelhttp.HeaderSetCookie), middleware.DefaultSessionIDCookieName+"=generated;")
}

func TestSessionID_disabled(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: middleware.DefaultSessionIDCookieName, Value: "cookie"})

	seen := serve(middleware.SessionID(
		middleware.SessionIDWithSetHeader(false),
		middleware.SessionIDWithSetContext(false),
	), httptest.NewRecorder(), r)
	require.NotNil(t, seen)

	assert.Empty(t, middleware.SessionIDFromContext(seen.Context()))
	assert.Empty(t, seen.Header.Get(keelhttp.HeaderXSessionID))
}

func TestSessionID_cookieError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	seen := serve(middleware.SessionID(
		middleware.SessionIDWithSetCookie(true),
		middleware.SessionIDWithCookie(cookie.New("session", cookie.WithDomainProvider(
			func(*http.Request) (string, error) { return "", cookie.ErrDomainNotAllowed },
		))),
	), rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	assert.Nil(t, seen)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Empty(t, rec.Header().Get(keelhttp.HeaderSetCookie))
}
