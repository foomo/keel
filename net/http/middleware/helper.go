package middleware

import (
	"net/http"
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
// [http.Request.AddCookie] alone would leave them in front of c.
func replaceCookie(r *http.Request, c *http.Cookie) {
	if len(r.CookiesNamed(c.Name)) > 0 {
		cookies := r.Cookies()
		r.Header.Del("Cookie")

		for _, value := range cookies {
			if value.Name != c.Name {
				r.AddCookie(value)
			}
		}
	}

	r.AddCookie(c)
}
