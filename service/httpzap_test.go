package service_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/foomo/keel/log"
	"github.com/foomo/keel/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// setupHTTPZap puts the global logger into a known state, restores it on
// cleanup and returns a function that sends a request to the service. Tests
// using it must not run in parallel.
func setupHTTPZap(t *testing.T) func(method, body string) *httptest.ResponseRecorder {
	t.Helper()

	logger := zap.L()
	level := log.AtomicLevel().Level()
	disableCaller := log.IsDisableCaller()
	disableStacktrace := log.IsDisableStacktrace()

	t.Cleanup(func() {
		log.AtomicLevel().SetLevel(level)
		assert.NoError(t, log.SetDisableCaller(disableCaller))
		assert.NoError(t, log.SetDisableStacktrace(disableStacktrace))
		zap.ReplaceGlobals(logger)
	})

	log.AtomicLevel().SetLevel(zap.InfoLevel)
	require.NoError(t, log.SetDisableCaller(true))
	require.NoError(t, log.SetDisableStacktrace(true))

	handler := service.NewHTTPZap(zap.NewNop(), "zap", "localhost:0", "/log").Server().Handler

	return func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), method, "/log", strings.NewReader(body)))

		return w
	}
}

// logError logs an error with the current global logger and returns the entry.
func logError(t *testing.T) observer.LoggedEntry {
	t.Helper()

	core, logs := observer.New(zap.ErrorLevel)
	l := log.Logger().WithOptions(zap.WrapCore(func(zapcore.Core) zapcore.Core { return core }))
	l.Error("test")
	require.Equal(t, 1, logs.Len())

	return logs.All()[0]
}

func TestHTTPZap_Get(t *testing.T) {
	request := setupHTTPZap(t)

	w := request(http.MethodGet, "")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"level":"info","disableCaller":true,"disableStacktrace":true}`, w.Body.String())
}

func TestHTTPZap_PutLevel(t *testing.T) {
	request := setupHTTPZap(t)

	// obtained before the change, which must apply to it as well
	l := log.Logger()
	require.False(t, l.Core().Enabled(zap.DebugLevel))

	w := request(http.MethodPut, `{"level":"debug"}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"level":"debug","disableCaller":true,"disableStacktrace":true}`, w.Body.String())
	require.Equal(t, zap.DebugLevel, log.AtomicLevel().Level())
	require.True(t, l.Core().Enabled(zap.DebugLevel))
}

func TestHTTPZap_PutCallerAndStacktrace(t *testing.T) {
	request := setupHTTPZap(t)

	entry := logError(t)
	require.False(t, entry.Caller.Defined)
	require.Empty(t, entry.Stack)

	w := request(http.MethodPut, `{"disableCaller":false}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"level":"info","disableCaller":false,"disableStacktrace":true}`, w.Body.String())

	entry = logError(t)
	require.True(t, entry.Caller.Defined)
	require.Empty(t, entry.Stack)

	w = request(http.MethodPut, `{"disableStacktrace":false}`)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"level":"info","disableCaller":false,"disableStacktrace":false}`, w.Body.String())
	require.NotEmpty(t, logError(t).Stack)
}

// TestHTTPZap_Rejected asserts rejected requests respond with an error and
// change nothing.
func TestHTTPZap_Rejected(t *testing.T) {
	request := setupHTTPZap(t)

	for _, tt := range []struct {
		name       string
		method     string
		body       string
		statusCode int
	}{
		{"invalid json", http.MethodPut, "{", http.StatusBadRequest},
		{"empty body", http.MethodPut, "", http.StatusBadRequest},
		{"no value", http.MethodPut, "{}", http.StatusBadRequest},
		{"unknown level", http.MethodPut, `{"disableCaller":false,"level":"nope"}`, http.StatusBadRequest},
		{"post", http.MethodPost, `{"level":"debug"}`, http.StatusMethodNotAllowed},
		{"delete", http.MethodDelete, "", http.StatusMethodNotAllowed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := request(tt.method, tt.body)
			assert.Equal(t, tt.statusCode, w.Code)
			assert.Contains(t, w.Body.String(), `"error":`)
			assert.Equal(t, zap.InfoLevel, log.AtomicLevel().Level())
			assert.True(t, log.IsDisableCaller())
		})
	}
}
