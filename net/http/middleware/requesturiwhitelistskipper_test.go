package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/foomo/keel/net/http/middleware"
)

func ExampleRequestURIWhitelistSkipper() {
	skip := middleware.RequestURIWhitelistSkipper("/login", "/search?q=a")

	for _, target := range []string{"/login", "/login?a=b", "/search?q=a", "/search", "/other"} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		fmt.Println(target, skip(r))
	}

	// Output:
	// /login false
	// /login?a=b true
	// /search?q=a false
	// /search true
	// /other true
}
