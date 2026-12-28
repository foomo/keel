package keel_test

import (
	"fmt"
	"io"
	"net/http"
	"testing"

	testingx "github.com/foomo/go/testing"
	"github.com/foomo/keel"
	"github.com/foomo/keel/service"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

// TestWithHTTPViperService asserts the option serves the config of the server.
// It is not parallel as it changes the default address.
//
//nolint:paralleltest
func TestWithHTTPViperService(t *testing.T) {
	addr := fmt.Sprintf("localhost:%d", testingx.FreePort(t))
	defaultAddr := service.DefaultHTTPViperAddr
	service.DefaultHTTPViperAddr = addr

	t.Cleanup(func() { service.DefaultHTTPViperAddr = defaultAddr })

	c := viper.New()
	c.Set("custom", "value")

	startServer(t, keel.NewServer(
		keel.WithContext(t.Context()),
		keel.WithLogger(zaptest.NewLogger(t)),
		keel.WithConfig(c),
		keel.WithHTTPViperService(true),
	))

	requireEventuallyStatus(t, "http://"+addr+"/config", http.StatusOK)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+addr+"/config", nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Contains(t, string(body), `"custom":"value"`)
}
