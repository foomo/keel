package service_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/foomo/goflux"
	"github.com/foomo/keel/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// fakeSubscriber blocks in Subscribe until its context is canceled and release
// is closed.
type fakeSubscriber struct {
	ctx      context.Context
	subject  string
	release  chan struct{}
	err      error
	closed   atomic.Bool
	closeErr error
}

func (s *fakeSubscriber) Subscribe(ctx context.Context, subject string, _ goflux.Handler[string]) error {
	s.ctx = ctx
	s.subject = subject

	if s.err != nil {
		return s.err
	}

	<-ctx.Done()
	<-s.release

	return nil
}

func (s *fakeSubscriber) Close() error {
	s.closed.Store(true)

	return s.closeErr
}

func newTestSubscription(subscriber goflux.Subscriber[string]) *service.Subscription[string] {
	return service.NewSubscription(zap.NewNop(), "test", subscriber, "subject",
		func(context.Context, goflux.Message[string]) error { return nil },
	)
}

func TestSubscription_StartError(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	s := newTestSubscription(&fakeSubscriber{err: boom})

	require.ErrorIs(t, s.Start(t.Context()), boom)
	require.ErrorIs(t, s.Healthz(), service.ErrServiceNotRunning)
}

// TestSubscription_Close asserts Close stops the subscription and waits for it,
// even if closing the subscriber fails.
func TestSubscription_Close(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		subscriber := &fakeSubscriber{release: make(chan struct{}), closeErr: errors.New("boom")}
		s := newTestSubscription(subscriber)

		require.ErrorIs(t, s.Healthz(), service.ErrServiceNotRunning)

		started := make(chan error, 1)
		go func() { started <- s.Start(t.Context()) }()

		synctest.Wait()
		require.NoError(t, s.Healthz())
		require.Equal(t, "subject", subscriber.subject)
		require.NoError(t, subscriber.ctx.Err())

		closed := make(chan error, 1)
		go func() { closed <- s.Close(t.Context()) }()

		synctest.Wait()
		assert.Equal(t, service.ErrServiceShutdown, context.Cause(subscriber.ctx))
		assert.True(t, subscriber.closed.Load(), "subscriber must be closed")
		assert.Empty(t, closed, "Close must wait for the subscription to end")

		close(subscriber.release)
		require.NoError(t, <-closed)
		require.NoError(t, <-started)
		require.ErrorIs(t, s.Healthz(), service.ErrServiceNotRunning)
	})
}

func TestSubscription_CloseBeforeStart(t *testing.T) {
	t.Parallel()

	subscriber := &fakeSubscriber{release: make(chan struct{})}
	close(subscriber.release)

	s := newTestSubscription(subscriber)

	require.NoError(t, s.Close(t.Context()))
	require.NoError(t, s.Start(t.Context()))
	require.ErrorIs(t, context.Cause(subscriber.ctx), service.ErrServiceShutdown)
}
