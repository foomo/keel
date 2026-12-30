package config

import (
	"context"
	"time"
)

// WatchBool is [Watch] for bool values.
func WatchBool(ctx context.Context, fn func() bool, callback func(bool)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchTime is [Watch] for time.Time values.
func WatchTime(ctx context.Context, fn func() time.Time, callback func(time.Time)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); !value.Equal(current) {
			current = value
			callback(current)
		}
	})
}

// WatchDuration is [Watch] for time.Duration values.
func WatchDuration(ctx context.Context, fn func() time.Duration, callback func(time.Duration)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchInt is [Watch] for int values.
func WatchInt(ctx context.Context, fn func() int, callback func(int)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchInt32 is [Watch] for int32 values.
func WatchInt32(ctx context.Context, fn func() int32, callback func(int32)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchInt64 is [Watch] for int64 values.
func WatchInt64(ctx context.Context, fn func() int64, callback func(int64)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchFloat64 is [Watch] for float64 values.
func WatchFloat64(ctx context.Context, fn func() float64, callback func(float64)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchString is [Watch] for string values.
func WatchString(ctx context.Context, fn func() string, callback func(string)) {
	current := fn()

	watch(ctx, func() {
		if value := fn(); value != current {
			current = value
			callback(current)
		}
	})
}

// WatchBoolChan is [WatchChan] for bool values.
func WatchBoolChan(ctx context.Context, fn func() bool, ch chan bool) {
	WatchChan(ctx, fn, ch)
}

// WatchTimeChan is [WatchChan] for time.Time values.
func WatchTimeChan(ctx context.Context, fn func() time.Time, ch chan time.Time) {
	WatchTime(ctx, fn, func(v time.Time) { send(ctx, ch, v) })
}

// WatchDurationChan is [WatchChan] for time.Duration values.
func WatchDurationChan(ctx context.Context, fn func() time.Duration, ch chan time.Duration) {
	WatchChan(ctx, fn, ch)
}

// WatchIntChan is [WatchChan] for int values.
func WatchIntChan(ctx context.Context, fn func() int, ch chan int) {
	WatchChan(ctx, fn, ch)
}

// WatchInt32Chan is [WatchChan] for int32 values.
func WatchInt32Chan(ctx context.Context, fn func() int32, ch chan int32) {
	WatchChan(ctx, fn, ch)
}

// WatchInt64Chan is [WatchChan] for int64 values.
func WatchInt64Chan(ctx context.Context, fn func() int64, ch chan int64) {
	WatchChan(ctx, fn, ch)
}

// WatchFloat64Chan is [WatchChan] for float64 values.
func WatchFloat64Chan(ctx context.Context, fn func() float64, ch chan float64) {
	WatchChan(ctx, fn, ch)
}

// WatchStringChan is [WatchChan] for string values.
func WatchStringChan(ctx context.Context, fn func() string, ch chan string) {
	WatchChan(ctx, fn, ch)
}

// watch calls fn every second in a new goroutine until ctx is done.
func watch(ctx context.Context, fn func()) {
	go func(ctx context.Context, fn func()) {
		for {
			select {
			case <-time.After(time.Second):
				fn()
			case <-ctx.Done():
				return
			}
		}
	}(ctx, fn)
}

// send sends v on ch unless ctx is done first.
func send[T any](ctx context.Context, ch chan<- T, v T) {
	select {
	case ch <- v:
	case <-ctx.Done():
	}
}
