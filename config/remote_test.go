package config_test

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/foomo/keel/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newConsul returns the address of a fake consul server. Each request for the
// key bumps the value of foo until it reaches last, later watches block.
func newConsul(t *testing.T, last int64) string {
	t.Helper()

	var index atomic.Int64

	done := make(chan struct{})

	svr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Has("index") && index.Load() >= last {
			select {
			case <-r.Context().Done():
			case <-done:
			}

			return
		}

		i := min(index.Add(1), last)
		value := fmt.Sprintf("foo: %d\nnested:\n  bar: %d\n", i, i)

		w.Header().Set("X-Consul-Index", fmt.Sprint(i))
		_, _ = fmt.Fprintf(w, `[{"Key":"test","Value":%q}]`, base64.StdEncoding.EncodeToString([]byte(value)))
	}))

	t.Cleanup(func() {
		// the client may reconnect at any time, and Close waits for its requests
		close(done)
		svr.CloseClientConnections()
		svr.Close()
	})

	return strings.TrimPrefix(svr.URL, "http://")
}

// TestWithRemoteConfig asserts remote changes arrive while values are read and
// registered. It relies on the race detector.
func TestWithRemoteConfig(t *testing.T) {
	const last = 200

	c := viper.New()
	c.SetConfigType("yaml")

	require.NoError(t, config.WithRemoteConfig(c, "consul", newConsul(t, last), "test"))

	foo := config.Get(c, "foo", 0)
	bar := config.GetInt(c, "nested.bar", 0)
	nested, err := config.GetStruct(c, "other", struct {
		Baz string `yaml:"baz"`
	}{Baz: "baz"})
	require.NoError(t, err)

	done := make(chan struct{})

	var wg sync.WaitGroup

	for i := range 4 {
		wg.Go(func() {
			for n := 0; ; n++ {
				select {
				case <-done:
					return
				default:
				}

				foo()
				bar()

				var v map[string]any
				if err := nested(&v); err != nil {
					t.Error(err)
				}

				config.GetString(c, fmt.Sprintf("key.%d.%d", i, n%10), "fallback")()
				config.Set(c, fmt.Sprintf("set.%d", i), n)
				config.AllSettings(c)
			}
		})
	}

	assert.Eventually(t, func() bool { return foo() == last && bar() == last }, 10*time.Second, 10*time.Millisecond)
	close(done)
	wg.Wait()
}

// TestWithRemoteConfig_second asserts a second source is rejected, as viper would
// ignore it, and that the first one is kept.
func TestWithRemoteConfig_second(t *testing.T) {
	c := viper.New()
	c.SetConfigType("yaml")

	require.NoError(t, config.WithRemoteConfig(c, "consul", newConsul(t, 1), "test"))
	require.ErrorContains(t, config.WithRemoteConfig(c, "consul", newConsul(t, 1), "test"), "only one")
	assert.Equal(t, 1, config.GetInt(c, "foo", 0)())
}

// TestWithRemoteConfig_unavailable asserts the reason is reported if the source
// cannot be reached, and that another source can be added afterwards.
func TestWithRemoteConfig_unavailable(t *testing.T) {
	c := viper.New()
	c.SetConfigType("yaml")

	require.ErrorContains(t, config.WithRemoteConfig(c, "consul", "127.0.0.1:1", "test"), "connection refused")
	require.NoError(t, config.WithRemoteConfig(c, "consul", newConsul(t, 1), "test"))
	assert.Equal(t, 1, config.GetInt(c, "foo", 0)())
}
