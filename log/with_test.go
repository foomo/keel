package log_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/log"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func ExampleWithError() {
	l := log.WithError(zap.NewExample(), errors.New("connection refused"))
	l.Error("failed to connect")

	// Output:
	// {"level":"error","msg":"failed to connect","error_type":"*errors.errorString","exception_message":"connection refused"}
}

// TestWith_nilLogger asserts a nil logger selects the global logger even if
// nothing is added.
func TestWith_nilLogger(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.RemoteAddr = ""

	assert.NotNil(t, log.WithTraceID(nil, t.Context()))
	assert.NotNil(t, log.WithHTTPSessionID(nil, r))
	assert.NotNil(t, log.WithHTTPRequestID(nil, r))
	assert.NotNil(t, log.WithHTTPReferer(nil, r))
	assert.NotNil(t, log.WithHTTPTrackingID(nil, r))
	assert.NotNil(t, log.WithHTTPClientIP(nil, r))
}
