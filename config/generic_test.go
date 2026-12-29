package config_test

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/foomo/keel/config"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ExampleGet() {
	c := viper.New()

	addr := config.Get(c, "service.addr", ":8080")
	fmt.Println(addr())

	// getters return the current value
	config.Set(c, "service.addr", ":9090")
	fmt.Println(addr())
	// Output:
	// :8080
	// :9090
}

func TestGet(t *testing.T) {
	c := viper.New()

	t.Run("string", func(t *testing.T) {
		fn := config.Get[string](c, "test.string", "fallback")
		assert.Equal(t, "fallback", fn())

		c.Set("test.string", "override")
		assert.Equal(t, "override", fn())
	})

	t.Run("int", func(t *testing.T) {
		fn := config.Get[int](c, "test.int", 42)
		assert.Equal(t, 42, fn())

		c.Set("test.int", 99)
		assert.Equal(t, 99, fn())
	})

	t.Run("bool", func(t *testing.T) {
		fn := config.Get[bool](c, "test.bool", true)
		assert.True(t, fn())

		c.Set("test.bool", false)
		assert.False(t, fn())
	})

	t.Run("duration", func(t *testing.T) {
		fn := config.Get[time.Duration](c, "test.duration", 5*time.Second)
		assert.Equal(t, 5*time.Second, fn())

		c.Set("test.duration", 10*time.Second)
		assert.Equal(t, 10*time.Second, fn())
	})

	t.Run("string slice", func(t *testing.T) {
		fn := config.Get[[]string](c, "test.strings", []string{"a", "b"})
		assert.Equal(t, []string{"a", "b"}, fn())

		c.Set("test.strings", []string{"c"})
		assert.Equal(t, []string{"c"}, fn())
	})
}

func TestMustGet(t *testing.T) {
	t.Run("panics when missing", func(t *testing.T) {
		c := viper.New()

		assert.Panics(t, func() {
			config.MustGet[string](c, "missing.key")
		})
	})

	t.Run("returns value when set", func(t *testing.T) {
		c := viper.New()
		c.Set("present.key", "hello")
		fn := config.MustGet[string](c, "present.key")
		assert.Equal(t, "hello", fn())
	})
}

func TestWatch(t *testing.T) {
	// viper is not safe for concurrent use, so the watched value is an atomic
	var value atomic.Int64

	ch := make(chan int64, 1)

	config.Watch(t.Context(), value.Load, func(v int64) {
		ch <- v
	})

	value.Store(2)

	select {
	case v := <-ch:
		assert.Equal(t, int64(2), v)
	case <-time.After(3 * time.Second):
		require.Fail(t, "watch callback not called within timeout")
	}
}

func TestWatchChan(t *testing.T) {
	var value atomic.Int64

	ch := make(chan int64, 1)
	config.WatchChan(t.Context(), value.Load, ch)

	value.Store(2)

	select {
	case v := <-ch:
		assert.Equal(t, int64(2), v)
	case <-time.After(3 * time.Second):
		require.Fail(t, "watch chan not notified within timeout")
	}
}
