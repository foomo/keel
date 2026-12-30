package middleware_test

import (
	"net/http"

	keelhttp "github.com/foomo/keel/net/http"
	"go.uber.org/zap"
)

// serve runs r through mw and returns the request as seen by the next handler,
// or nil if the next handler was not called.
func serve(mw keelhttp.Middleware, w http.ResponseWriter, r *http.Request) *http.Request {
	var seen *http.Request

	mw(zap.NewNop(), "test", http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r
	})).ServeHTTP(w, r)

	return seen
}
