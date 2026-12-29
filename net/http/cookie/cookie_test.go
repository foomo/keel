package cookie_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/foomo/keel/net/http/cookie"
)

func ExampleCookie_Set() {
	c := cookie.New("session",
		cookie.WithExpires(24*time.Hour),
		cookie.WithTimeProvider(func() time.Time {
			return time.Date(2021, time.January, 1, 11, 0, 0, 0, time.UTC)
		}),
	)

	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com/", nil)

	if _, err := c.Set(w, r, "value"); err != nil {
		panic(err)
	}

	fmt.Println(w.Header().Get("Set-Cookie"))
	// Output: session=value; Path=/; Domain=example.com; Expires=Sat, 02 Jan 2021 11:00:00 GMT; HttpOnly; Secure
}

func TestCookie_Set(t *testing.T) {
	t.Parallel()

	t.Run("overrides apply to a single call", func(t *testing.T) {
		t.Parallel()

		c := cookie.New("session")
		w := httptest.NewRecorder()
		r := newRequest(t, "example.com")

		_, err := c.Set(w, r, "first",
			cookie.WithSecure(false),
			cookie.WithHTTPOnly(false),
			cookie.WithPath("/admin"),
			cookie.WithMaxAge(60),
			cookie.WithSameSite(http.SameSiteStrictMode),
		)
		require.NoError(t, err)

		_, err = c.Set(w, r, "second")
		require.NoError(t, err)

		assert.Equal(t, []string{
			"session=first; Path=/admin; Domain=example.com; Max-Age=60; SameSite=Strict",
			"session=second; Path=/; Domain=example.com; HttpOnly; Secure",
		}, w.Header().Values("Set-Cookie"))
	})

	t.Run("rejected domain writes nothing", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()

		value, err := newRestrictedCookie().Set(w, newRequest(t, "example.com"), "value")
		require.ErrorIs(t, err, cookie.ErrDomainNotAllowed)
		assert.Nil(t, value)
		assert.Empty(t, w.Header())
	})
}

func TestCookie_Delete(t *testing.T) {
	t.Parallel()

	t.Run("expires the cookie", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := newRequest(t, "example.com")
		r.AddCookie(&http.Cookie{Name: "session", Value: "value"})

		require.NoError(t, cookie.New("session", cookie.WithMaxAge(60)).Delete(w, r))

		// a negative MaxAge is sent as zero
		assert.Equal(t, "session=; Path=/; Domain=example.com; Max-Age=0; HttpOnly; Secure", w.Header().Get("Set-Cookie"))
	})

	t.Run("without the cookie", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := newRequest(t, "example.com")
		r.AddCookie(&http.Cookie{Name: "other", Value: "value"})

		require.NoError(t, cookie.New("session").Delete(w, r))
		assert.Empty(t, w.Header())
	})

	t.Run("rejected domain", func(t *testing.T) {
		t.Parallel()

		w := httptest.NewRecorder()
		r := newRequest(t, "example.com")
		r.AddCookie(&http.Cookie{Name: "session", Value: "value"})

		require.ErrorIs(t, newRestrictedCookie().Delete(w, r), cookie.ErrDomainNotAllowed)
		assert.Empty(t, w.Header())
	})
}

// newRestrictedCookie returns a cookie that is only allowed on foo.com.
func newRestrictedCookie() cookie.Cookie {
	return cookie.New("session", cookie.WithDomainProvider(
		cookie.NewDomainProvider(cookie.DomainProviderWithDomains("foo.com")),
	))
}

func newRequest(t *testing.T, host string) *http.Request {
	t.Helper()

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.Host = host

	return r
}
