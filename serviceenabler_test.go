package keel_test

import (
	"context"
	"testing"

	"github.com/foomo/keel"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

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
