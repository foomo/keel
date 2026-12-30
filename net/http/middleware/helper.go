package middleware

import (
	"net/http"
	"slices"
	"strings"

	keelhttp "github.com/foomo/keel/net/http"
)

// requireCookieValue reports a cookie with an empty value as missing. It takes the
// results of [http.Request.Cookie].
func requireCookieValue(c *http.Cookie, err error) (*http.Cookie, error) {
	if err == nil && c.Value == "" {
		return nil, http.ErrNoCookie
	}

	return c, err
}

// replaceCookie adds c to the request instead of cookies with the same name.
// [http.Request.AddCookie] alone would leave them in front of c. Other cookies are
// kept as they are, also those [http.Request.Cookies] does not parse.
func replaceCookie(r *http.Request, c *http.Cookie) {
	if len(r.CookiesNamed(c.Name)) > 0 {
		parts := strings.Split(strings.Join(r.Header.Values(keelhttp.HeaderCookie), ";"), ";")
		for i, part := range parts {
			parts[i] = strings.TrimSpace(part)
		}

		parts = slices.DeleteFunc(parts, func(part string) bool {
			name, _, _ := strings.Cut(part, "=")
			return part == "" || strings.TrimSpace(name) == c.Name
		})

		r.Header.Del(keelhttp.HeaderCookie)

		if len(parts) > 0 {
			r.Header.Set(keelhttp.HeaderCookie, strings.Join(parts, "; "))
		}
	}

	r.AddCookie(c)
}
