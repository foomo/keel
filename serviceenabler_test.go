package keel_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/foomo/keel"
	"github.com/foomo/keel/config"
	"github.com/foomo/keel/service"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

func ExampleNewServiceEnabler() {
	c := viper.New()
	enabled := config.GetBool(c, "service.enabled", true)
	events := make(chan string)

	enabler := keel.NewServiceEnabler(zap.NewNop(), "service-enabler",
		func() keel.Service {
			return service.NewGoRoutine(zap.NewNop(), "demo", func(ctx context.Context, l *zap.Logger) error {
				events <- "started"

				<-ctx.Done()

				events <- "stopped"

				return nil
			})
		},
		enabled,
	)

	// a server does this for all services added with AddService
	go func() { _ = enabler.Start(context.Background()) }()

	defer func() { _ = enabler.Close(context.Background()) }()

	fmt.Println(<-events)

	// the change is noticed within a second
	config.Set(c, "service.enabled", false)
	fmt.Println(<-events)

	// Output:
	// started
	// stopped
}

// stopperService is a [keel.Service] that is stopped by Stop instead of Close.
type stopperService struct {
	started chan struct{}
	stopped chan struct{}
}

func (s *stopperService) Start(_ context.Context) error {
	close(s.started)
	<-s.stopped

	return nil
}

func (s *stopperService) Stop() {
	close(s.stopped)
}

// TestServiceEnabler_stopper asserts that a wrapped service is stopped with the
// same methods the server uses, not only with Close.
func TestServiceEnabler_stopper(t *testing.T) {
	t.Parallel()

	svc := &stopperService{started: make(chan struct{}), stopped: make(chan struct{})}
	inst := keel.NewServiceEnabler(zaptest.NewLogger(t), "stopper",
		func() keel.Service { return svc },
		func() bool { return true },
	)

	done := make(chan error, 1)

	go func() { done <- inst.Start(context.WithoutCancel(t.Context())) }()

	receive(t, svc.started, "service was not started")
	require.NoError(t, inst.Close(t.Context()))
	require.NoError(t, receive(t, done, "service was not stopped"))
}

// TestServiceEnabler_closeWhileStarting asserts Close stops a service that is
// being created at the same time.
func TestServiceEnabler_closeWhileStarting(t *testing.T) {
	t.Parallel()

	creating, release := make(chan struct{}), make(chan struct{})
	svc := &stopperService{started: make(chan struct{}), stopped: make(chan struct{})}
	inst := keel.NewServiceEnabler(zaptest.NewLogger(t), "stopper",
		func() keel.Service {
			close(creating)
			<-release

			return svc
		},
		func() bool { return true },
	)

	started, closed := make(chan error, 1), make(chan error, 1)

	go func() { started <- inst.Start(t.Context()) }()

	receive(t, creating, "service was not created")

	go func() { closed <- inst.Close(t.Context()) }()

	// give Close the time to miss the service
	time.Sleep(50 * time.Millisecond)
	close(release)

	require.NoError(t, receive(t, closed, "enabler was not closed"))
	require.NoError(t, receive(t, started, "service was not stopped"))
}

// TestServiceEnabler_closeBeforeStart asserts no service is created once the
// enabler is closed.
func TestServiceEnabler_closeBeforeStart(t *testing.T) {
	t.Parallel()

	inst := keel.NewServiceEnabler(zaptest.NewLogger(t), "closed",
		func() keel.Service {
			t.Error("service must not be created")
			return keel.ServiceFunc(func(context.Context) error { return nil })
		},
		func() bool { return true },
	)

	require.NoError(t, inst.Close(t.Context()))
	require.NoError(t, inst.Start(t.Context()))
}

// contextService is a [keel.Service] that reports the context of its Close.
type contextService struct {
	testCloser
}

func (s *contextService) Start(_ context.Context) error { return nil }

// TestServiceEnabler_closeContext asserts the service is closed with the context
// passed to Close, so the graceful period applies to it.
func TestServiceEnabler_closeContext(t *testing.T) {
	t.Parallel()

	calls := make(chan closerCall, 1)
	inst := keel.NewServiceEnabler(zaptest.NewLogger(t), "context",
		func() keel.Service { return &contextService{testCloser{name: "service", calls: calls}} },
		func() bool { return true },
	)

	require.NoError(t, inst.Start(t.Context()))

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	require.NoError(t, inst.Close(ctx))
	require.True(t, receive(t, calls, "service was not closed").hasDeadline)
}
