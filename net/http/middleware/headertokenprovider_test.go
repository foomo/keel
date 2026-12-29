package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"

	"github.com/foomo/keel/net/http/middleware"
)

func ExampleHeaderTokenProvider() {
	provider := middleware.HeaderTokenProvider(
		middleware.HeaderTokenProviderWithHeader("X-Api-Key"),
		middleware.HeaderTokenProviderWithPrefix("Key "),
	)

	for _, value := range []string{"Key secret", "", "Bearer secret"} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
		r.Header.Set("X-Api-Key", value)

		token, err := provider(r)
		fmt.Printf("%q %v\n", token, err)
	}

	// Output:
	// "secret" <nil>
	// "" <nil>
	// "" malformed bearer token
}
