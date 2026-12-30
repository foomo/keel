package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/cookie"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTrackingID(t *testing.T) {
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
				r.Header.Set(keelhttp.HeaderXTrackingID, tt.header)
			}

			if tt.cookie != "" {
				r.AddCookie(&http.Cookie{Name: middleware.DefaultTrackingIDCookieName, Value: tt.cookie})
			}

			rec := httptest.NewRecorder()
			seen := serve(middleware.TrackingID(middleware.TrackingIDWithSetCookie(tt.setCookie)), rec, r)
			require.NotNil(t, seen)

			assert.Equal(t, tt.want, middleware.TrackingIDFromContext(seen.Context()))
			assert.Equal(t, tt.want, seen.Header.Get(keelhttp.HeaderXTrackingID))
			assert.Empty(t, rec.Header().Get(keelhttp.HeaderSetCookie))
		})
	}
}

func TestTrackingID_generated(t *testing.T) {
	t.Parallel()

	ids := map[string]bool{}

	for range 2 {
		rec := httptest.NewRecorder()
		seen := serve(middleware.TrackingID(middleware.TrackingIDWithSetCookie(true)), rec,
			httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		require.NotNil(t, seen)

		id := middleware.TrackingIDFromContext(seen.Context())
		require.NotEmpty(t, id)
		assert.Equal(t, id, seen.Header.Get(keelhttp.HeaderXTrackingID))

		ids[id] = true

		requestCookie, err := seen.Cookie(middleware.DefaultTrackingIDCookieName)
		require.NoError(t, err)
		assert.Equal(t, id, requestCookie.Value)

		responseCookie, err := http.ParseSetCookie(rec.Header().Get(keelhttp.HeaderSetCookie))
		require.NoError(t, err)
		assert.Equal(t, middleware.DefaultTrackingIDCookieName, responseCookie.Name)
		assert.Equal(t, id, responseCookie.Value)
		assert.True(t, responseCookie.Secure)
		assert.True(t, responseCookie.HttpOnly)
	}

	assert.Len(t, ids, 2)
}

// TestTrackingID_emptyCookie asserts an empty cookie is replaced, also for handlers
// that read the cookie of the request, and other cookies are kept.
func TestTrackingID_emptyCookie(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	// Go does not parse the value of b
	r.Header.Set(keelhttp.HeaderCookie, "a=1; "+middleware.DefaultTrackingIDCookieName+"=; b={\"c\":2}")

	rec := httptest.NewRecorder()
	seen := serve(middleware.TrackingID(
		middleware.TrackingIDWithSetCookie(true),
		middleware.TrackingIDWithGenerator(func() string { return "generated" }),
	), rec, r)
	require.NotNil(t, seen)

	assert.Equal(t, "generated", middleware.TrackingIDFromContext(seen.Context()))
	assert.Equal(t, "generated", seen.Header.Get(keelhttp.HeaderXTrackingID))
	assert.Equal(t, "a=1; b={\"c\":2}; "+middleware.DefaultTrackingIDCookieName+"=generated", seen.Header.Get(keelhttp.HeaderCookie))
	assert.Contains(t, rec.Header().Get(keelhttp.HeaderSetCookie), middleware.DefaultTrackingIDCookieName+"=generated;")
}

func TestTrackingID_disabled(t *testing.T) {
	t.Parallel()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.AddCookie(&http.Cookie{Name: middleware.DefaultTrackingIDCookieName, Value: "cookie"})

	seen := serve(middleware.TrackingID(
		middleware.TrackingIDWithSetHeader(false),
		middleware.TrackingIDWithSetContext(false),
	), httptest.NewRecorder(), r)
	require.NotNil(t, seen)

	assert.Empty(t, middleware.TrackingIDFromContext(seen.Context()))
	assert.Empty(t, seen.Header.Get(keelhttp.HeaderXTrackingID))
}

func TestTrackingID_cookieError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	seen := serve(middleware.TrackingID(
		middleware.TrackingIDWithSetCookie(true),
		middleware.TrackingIDWithCookie(cookie.New("tracking", cookie.WithDomainProvider(
			func(*http.Request) (string, error) { return "", cookie.ErrDomainNotAllowed },
		))),
	), rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	assert.Nil(t, seen)
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Empty(t, rec.Header().Get(keelhttp.HeaderSetCookie))
}
