package service_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/service"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap/zaptest"
)

// TestNewHTTPPProf asserts the index and the named profiles are served below any
// path, not only below /debug/pprof.
func TestNewHTTPPProf(t *testing.T) {
	t.Parallel()

	for _, path := range []string{service.DefaultHTTPPProfPath, "/custom"} {
		handler := service.NewHTTPPProf(zaptest.NewLogger(t), "pprof", "localhost:0", path).Server().Handler

		get := func(target string) string {
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
			assert.Equal(t, http.StatusOK, w.Code, target)

			return w.Body.String()
		}

		assert.Contains(t, get(path+"/"), "Types of profiles available")
		assert.Contains(t, get(path+"/goroutine?debug=1"), "goroutine profile: total")
	}
}
