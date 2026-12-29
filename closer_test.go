package keel_test

import (
	"context"
	"errors"
	"testing"

	"github.com/foomo/keel"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// One func adapter per closer interface.
type (
	closePlainFunc        func()
	closeErrorFunc        func() error
	closeContextFunc      func(ctx context.Context)
	closeErrorContextFunc func(ctx context.Context) error

	shutdownPlainFunc        func()
	shutdownErrorFunc        func() error
	shutdownContextFunc      func(ctx context.Context)
	shutdownErrorContextFunc func(ctx context.Context) error

	stopPlainFunc        func()
	stopErrorFunc        func() error
	stopContextFunc      func(ctx context.Context)
	stopErrorContextFunc func(ctx context.Context) error

	unsubscribePlainFunc        func()
	unsubscribeErrorFunc        func() error
	unsubscribeContextFunc      func(ctx context.Context)
	unsubscribeErrorContextFunc func(ctx context.Context) error
)

func (f closePlainFunc) Close()                                 { f() }
func (f closeErrorFunc) Close() error                           { return f() }
func (f closeContextFunc) Close(ctx context.Context)            { f(ctx) }
func (f closeErrorContextFunc) Close(ctx context.Context) error { return f(ctx) }

func (f shutdownPlainFunc) Shutdown()                                 { f() }
func (f shutdownErrorFunc) Shutdown() error                           { return f() }
func (f shutdownContextFunc) Shutdown(ctx context.Context)            { f(ctx) }
func (f shutdownErrorContextFunc) Shutdown(ctx context.Context) error { return f(ctx) }

func (f stopPlainFunc) Stop()                                 { f() }
func (f stopErrorFunc) Stop() error                           { return f() }
func (f stopContextFunc) Stop(ctx context.Context)            { f(ctx) }
func (f stopErrorContextFunc) Stop(ctx context.Context) error { return f(ctx) }

func (f unsubscribePlainFunc) Unsubscribe()                                 { f() }
func (f unsubscribeErrorFunc) Unsubscribe() error                           { return f() }
func (f unsubscribeContextFunc) Unsubscribe(ctx context.Context)            { f(ctx) }
func (f unsubscribeErrorContextFunc) Unsubscribe(ctx context.Context) error { return f(ctx) }

// closeRecorder records the calls of its methods, which have the signatures of
// the closer interfaces. Those returning an error always fail.
type closeRecorder struct {
	calls int
	ctx   context.Context
}

func (r *closeRecorder) plain() { r.calls++ }

func (r *closeRecorder) withError() error {
	r.calls++

	return errors.New("boom")
}

func (r *closeRecorder) withContext(ctx context.Context) {
	r.calls++
	r.ctx = ctx
}

func (r *closeRecorder) withErrorContext(ctx context.Context) error {
	r.withContext(ctx)

	return errors.New("boom")
}

// TestCloserVariants asserts every closer interface is called exactly once with
// the finalization context, and that its error is logged without failing the
// job or stopping the next closer.
func TestCloserVariants(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name        string
		closer      func(r *closeRecorder) any
		wantError   bool
		wantContext bool
	}{
		{"Closer", func(r *closeRecorder) any { return closePlainFunc(r.plain) }, false, false},
		{"ErrorCloser", func(r *closeRecorder) any { return closeErrorFunc(r.withError) }, true, false},
		{"CloserWithContext", func(r *closeRecorder) any { return closeContextFunc(r.withContext) }, false, true},
		{"ErrorCloserWithContext", func(r *closeRecorder) any { return closeErrorContextFunc(r.withErrorContext) }, true, true},
		{"Shutdowner", func(r *closeRecorder) any { return shutdownPlainFunc(r.plain) }, false, false},
		{"ErrorShutdowner", func(r *closeRecorder) any { return shutdownErrorFunc(r.withError) }, true, false},
		{"ShutdownerWithContext", func(r *closeRecorder) any { return shutdownContextFunc(r.withContext) }, false, true},
		{"ErrorShutdownerWithContext", func(r *closeRecorder) any { return shutdownErrorContextFunc(r.withErrorContext) }, true, true},
		{"Stopper", func(r *closeRecorder) any { return stopPlainFunc(r.plain) }, false, false},
		{"ErrorStopper", func(r *closeRecorder) any { return stopErrorFunc(r.withError) }, true, false},
		{"StopperWithContext", func(r *closeRecorder) any { return stopContextFunc(r.withContext) }, false, true},
		{"ErrorStopperWithContext", func(r *closeRecorder) any { return stopErrorContextFunc(r.withErrorContext) }, true, true},
		{"Unsubscriber", func(r *closeRecorder) any { return unsubscribePlainFunc(r.plain) }, false, false},
		{"ErrorUnsubscriber", func(r *closeRecorder) any { return unsubscribeErrorFunc(r.withError) }, true, false},
		{"UnsubscriberWithContext", func(r *closeRecorder) any { return unsubscribeContextFunc(r.withContext) }, false, true},
		{"ErrorUnsubscriberWithContext", func(r *closeRecorder) any { return unsubscribeErrorContextFunc(r.withErrorContext) }, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zap.WarnLevel)
			recorder := &closeRecorder{}
			next := &recordCloser{}

			j := keel.NewJob(keel.JobWithLogger(zap.New(core)))
			j.AddClosers(tt.closer(recorder), next)

			require.NoError(t, j.RunE())
			assert.Equal(t, 1, recorder.calls)
			assert.True(t, next.closed.Load(), "next closer must run")

			wantFailed := 0
			if tt.wantError {
				wantFailed = 1
			}

			assert.Equal(t, wantFailed, logs.FilterMessage("keel closer failed").Len())

			if tt.wantContext {
				require.NotNil(t, recorder.ctx)

				_, hasDeadline := recorder.ctx.Deadline()
				assert.True(t, hasDeadline, "context must be bounded by the graceful period")
			}
		})
	}
}
