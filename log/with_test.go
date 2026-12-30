package log_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/foomo/keel/log"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func ExampleWithHTTPRequest() {
	r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com/products", nil)
	r.Header.Set("X-Request-ID", "my-request-id")

	l := log.WithHTTPRequest(zap.NewExample(), r)
	l.Info("handled request")

	// Output:
	// {"level":"info","msg":"handled request","host_name":"example.com","http_request_header_x-request-id":["my-request-id"],"url_scheme":"https","network_protocol_name":"HTTP","network_protocol_version":"1.1","client_address":"192.0.2.1","url_path":"/products","user_agent_name":"","http_request_method":"GET","http_request_size":0}
}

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
