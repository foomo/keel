package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func ExampleRecover() {
	handler := middleware.Recover()(zap.NewNop(), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	fmt.Println(w.Code)
	// Output: 500
}

// TestRecover_stackTrace asserts the stack trace of a panic is logged once,
// whether Logger wraps Recover or not.
func TestRecover_stackTrace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		middlewares []keelhttp.Middleware
		wantMessage string
		wantStack   bool
	}{
		{
			name:        "logger outermost",
			middlewares: []keelhttp.Middleware{middleware.Recover(), middleware.Logger()},
			wantMessage: "handled http request",
			wantStack:   true,
		},
		{
			name:        "recover outermost",
			middlewares: []keelhttp.Middleware{middleware.Logger(), middleware.Recover()},
			wantMessage: "http server error",
			wantStack:   true,
		},
		{
			name:        "disabled",
			middlewares: []keelhttp.Middleware{middleware.Recover(middleware.RecoverWithDisablePrintStack(true)), middleware.Logger()},
			wantMessage: "handled http request",
			wantStack:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zap.DebugLevel)
			handler := keelhttp.Compose(zap.New(core), "test", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				panic("boom")
			}), tt.middlewares...)

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

			assert.Equal(t, http.StatusInternalServerError, rec.Code)
			require.Equal(t, 1, logs.Len())

			entry := logs.All()[0]
			assert.Equal(t, tt.wantMessage, entry.Message)

			if stack, ok := entry.ContextMap()["exception_stacktrace"]; tt.wantStack {
				assert.Contains(t, stack, "recover_test.go")
			} else {
				assert.False(t, ok)
			}
		})
	}
}
