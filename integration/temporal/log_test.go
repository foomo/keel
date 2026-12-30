package keeltemporal_test

import (
	"context"
	"errors"
	"testing"
	"time"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	tlog "go.temporal.io/sdk/log"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

// TestLogger_caller asserts entries name the function that logs them as caller,
// however often the SDK or the helpers wrap the logger.
func TestLogger_caller(t *testing.T) {
	t.Parallel()

	field := zap.String("key", "value")

	// logAll logs through l in all supported ways
	logAll := func(l tlog.Logger) {
		l.Debug("test")
		l.Info("test")
		l.Info("test", "Error", "failed")
		l.Warn("test")
		l.Error("test")

		tlog.With(l, "key", "value").Info("test")
		tlog.With(tlog.With(l, "key", "value"), "other", "value").Info("test")
		keeltemporal.LoggerWith(l, field).Info("test")

		keeltemporal.Debug(l, "test", field)
		keeltemporal.Info(l, "test", field)
		keeltemporal.Warn(l, "test", field)
		keeltemporal.Error(l, errors.New("failed"), "test", field)
	}

	const perCall = 12

	core, logs := observer.New(zap.DebugLevel)
	l := keeltemporal.NewLogger(zap.New(core, zap.AddCaller()))

	var suite testsuite.WorkflowTestSuite
	suite.SetLogger(l)

	logAll(l)

	env := suite.NewTestWorkflowEnvironment()
	env.RegisterActivityWithOptions(func(ctx context.Context) error {
		logAll(activity.GetLogger(ctx))
		logAll(keeltemporal.GetActivityLogger(ctx, field))

		return nil
	}, activity.RegisterOptions{Name: "test"})
	env.ExecuteWorkflow(func(ctx workflow.Context) error {
		logAll(workflow.GetLogger(ctx))
		logAll(keeltemporal.GetWorkflowLogger(ctx, field))

		ctx = keeltemporal.WithActivityOptions(ctx, keeltemporal.ActivityOptionsWithStartToCloseTimeout(time.Minute))

		return workflow.ExecuteActivity(ctx, "test").Get(ctx, nil)
	})
	require.NoError(t, env.GetWorkflowError())

	// every line of logAll is logged by each of the five loggers
	lines := map[int]int{}

	for _, entry := range logs.FilterMessage("test").All() {
		assert.Contains(t, entry.Caller.TrimmedPath(), "temporal/log_test.go:")

		lines[entry.Caller.Line]++
	}

	assert.Len(t, lines, perCall)

	for line, count := range lines {
		assert.Equal(t, 5, count, "line %d", line)
	}
}
