package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/foomo/keel/net/http/middleware"
)

func ExampleRequestURIBlacklistSkipper() {
	skip := middleware.RequestURIBlacklistSkipper("/healthz", "/search?q=a")

	for _, target := range []string{"/healthz", "/healthz?a=b", "/search?q=a", "/search", "/other"} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
		fmt.Println(target, skip(r))
	}

	// Output:
	// /healthz true
	// /healthz?a=b false
	// /search?q=a true
	// /search false
	// /other false
}
