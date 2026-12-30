package config_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/foomo/keel/config"
	"github.com/stretchr/testify/require"
)

// poll lets a watcher poll several times.
func poll() {
	time.Sleep(3 * time.Second)
	synctest.Wait()
}

// TestWatch_changes asserts watchers report each change once and stop polling
// when the context is done. The bubble fails if their goroutine does not end.
func TestWatch_changes(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		watch func(ctx context.Context, fn func() int64, ch chan int64)
	}{
		{"callback", func(ctx context.Context, fn func() int64, ch chan int64) {
			config.WatchInt64(ctx, fn, func(v int64) { ch <- v })
		}},
		{"chan", config.WatchInt64Chan},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var value, polls atomic.Int64

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				ch := make(chan int64, 10)

				tt.watch(ctx, func() int64 {
					polls.Add(1)
					return value.Load()
				}, ch)

				poll()
				require.Empty(t, ch, "unchanged value must not be reported")

				for _, v := range []int64{2, 3} {
					value.Store(v)
					poll()
					require.Len(t, ch, 1, "change must be reported once")
					require.Equal(t, v, <-ch)
				}

				cancel()
				synctest.Wait()

				before := polls.Load()

				value.Store(4)
				poll()
				require.Empty(t, ch, "change after cancel must not be reported")
				require.Equal(t, before, polls.Load(), "polling must stop after cancel")
			})
		})
	}
}

// TestWatchChan_blockedSend asserts a send nobody receives ends with the context.
// The bubble fails if the goroutine of the watcher does not end.
func TestWatchChan_blockedSend(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		watch func(ctx context.Context, value *atomic.Int64)
	}{
		{"generic", func(ctx context.Context, value *atomic.Int64) {
			config.WatchChan(ctx, value.Load, make(chan int64))
		}},
		{"typed", func(ctx context.Context, value *atomic.Int64) {
			config.WatchInt64Chan(ctx, value.Load, make(chan int64))
		}},
		{"time", func(ctx context.Context, value *atomic.Int64) {
			config.WatchTimeChan(ctx, func() time.Time { return time.Unix(value.Load(), 0) }, make(chan time.Time))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				var value atomic.Int64

				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()

				tt.watch(ctx, &value)
				value.Store(1)
				poll()
			})
		})
	}
}

// TestWatchTime_sameInstant asserts times are compared as instants, so another
// location is not a change.
func TestWatchTime_sameInstant(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var value atomic.Pointer[time.Time]

		set := func(v time.Time) { value.Store(&v) }
		now := time.Now()
		ch := make(chan time.Time, 10)

		set(now.UTC())
		config.WatchTime(t.Context(), func() time.Time { return *value.Load() }, func(v time.Time) { ch <- v })

		set(now.In(time.FixedZone("test", 3600)))
		poll()
		require.Empty(t, ch)

		set(now.Add(time.Minute))
		poll()
		require.Len(t, ch, 1)
	})
}
