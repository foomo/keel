package keeltemporal_test

import (
	"errors"
	"testing"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/worker"
	"go.uber.org/zap"
)

type testWorker struct {
	worker.Worker

	startErr error
	calls    []string
}

func (w *testWorker) Start() error {
	w.calls = append(w.calls, "start")
	return w.startErr
}

func (w *testWorker) Stop() { w.calls = append(w.calls, "stop") }

// TestService asserts the service starts and stops the worker and reports a
// failed start.
func TestService(t *testing.T) {
	t.Parallel()

	w := &testWorker{}
	s := keeltemporal.NewService(zap.NewNop(), "test", w)

	assert.Equal(t, "test", s.Name())
	require.NoError(t, s.Start(t.Context()))
	require.NoError(t, s.Close(t.Context()))
	assert.Equal(t, []string{"start", "stop"}, w.calls)

	w.startErr = errors.New("failed")
	require.ErrorIs(t, s.Start(t.Context()), w.startErr)
}
