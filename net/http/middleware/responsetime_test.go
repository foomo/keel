package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"time"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func ExampleResponseTime() {
	core, logs := observer.New(zap.WarnLevel)

	handler := middleware.ResponseTime(
		// log a warning if a response takes longer
		middleware.ResponseTimeWithMaxDuration(time.Millisecond),
	)(zap.New(core), "demo", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(5 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil))

	fmt.Println("header set:", w.Header().Get(keelhttp.HeaderXResponseTime) != "")

	for _, entry := range logs.All() {
		fmt.Println(entry.Level, entry.Message)
	}

	// Output:
	// header set: true
	// warn max response time exceeded
}
