package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func ExampleSkip() {
	notFound := func(l *zap.Logger, name string, next http.Handler) http.Handler {
		return http.NotFoundHandler()
	}

	handler := middleware.Skip(notFound,
		middleware.RequestURIBlacklistSkipper("/healthz"),
	)(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	for _, target := range []string{"/healthz", "/"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil))

		fmt.Println(target, w.Code)
	}

	// Output:
	// /healthz 200
	// / 404
}

func TestSkip(t *testing.T) {
	t.Parallel()

	reject := func(*zap.Logger, string, http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusForbidden)
		})
	}
	yes := func(*http.Request) bool { return true }
	no := func(*http.Request) bool { return false }

	tests := []struct {
		name     string
		skippers []middleware.Skipper
		want     int
	}{
		{name: "no skippers", want: http.StatusForbidden},
		{name: "none matches", skippers: []middleware.Skipper{no, no}, want: http.StatusForbidden},
		{name: "one matches", skippers: []middleware.Skipper{no, yes}, want: http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			seen := serve(middleware.Skip(reject, tt.skippers...), rec,
				httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

			assert.Equal(t, tt.want, rec.Code)
			assert.Equal(t, tt.want == http.StatusOK, seen != nil, "next called")
		})
	}
}
