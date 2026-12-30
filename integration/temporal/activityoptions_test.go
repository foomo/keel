package keeltemporal_test

import (
	"testing"
	"time"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

// TestWithActivityOptions asserts every option sets its own field, options of the
// context are kept and the parent context is not changed.
func TestWithActivityOptions(t *testing.T) {
	t.Parallel()

	var (
		suite                   testsuite.WorkflowTestSuite
		parent, child, override workflow.ActivityOptions
	)

	policy := &temporal.RetryPolicy{MaximumAttempts: 3}

	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(func(ctx workflow.Context) error {
		parentCtx := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{Summary: "summary"})
		childCtx := keeltemporal.WithActivityOptions(parentCtx,
			keeltemporal.ActivityOptionsWithTaskQueue("queue"),
			keeltemporal.ActivityOptionsWithScheduleToCloseTimeout(1*time.Second),
			keeltemporal.ActivityOptionsWithScheduleToStartTimeout(2*time.Second),
			keeltemporal.ActivityOptionsWithStartToCloseTimeout(3*time.Second),
			keeltemporal.ActivityOptionsWithHeartbeatTimeout(4*time.Second),
			keeltemporal.ActivityOptionsWithWaitForCancellation(true),
			keeltemporal.ActivityOptionsWithActivityID("id"),
			keeltemporal.ActivityOptionsWithRetryPolicy(policy),
		)
		overrideCtx := keeltemporal.WithActivityOptions(childCtx, keeltemporal.ActivityOptionsWithTaskQueue("other"))

		parent = workflow.GetActivityOptions(parentCtx)
		child = workflow.GetActivityOptions(childCtx)
		override = workflow.GetActivityOptions(overrideCtx)

		return nil
	})
	require.NoError(t, env.GetWorkflowError())

	assert.Empty(t, parent.ActivityID)
	assert.Zero(t, parent.StartToCloseTimeout)

	expected := parent
	expected.TaskQueue = "queue"
	expected.ScheduleToCloseTimeout = 1 * time.Second
	expected.ScheduleToStartTimeout = 2 * time.Second
	expected.StartToCloseTimeout = 3 * time.Second
	expected.HeartbeatTimeout = 4 * time.Second
	expected.WaitForCancellation = true
	expected.ActivityID = "id"
	expected.RetryPolicy = policy
	assert.Equal(t, expected, child)
	assert.Equal(t, "summary", child.Summary)

	expected.TaskQueue = "other"
	assert.Equal(t, expected, override)
}
