package keeltemporal_test

import (
	"context"
	"errors"
	"testing"
	"time"

	keeltemporal "github.com/foomo/keel/integration/temporal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
	"go.uber.org/zap"
)

// TestErrors asserts errors are recognized as a workflow receives them: wrapped
// and converted by the SDK.
func TestErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		activity func() error
		// expected matches
		activityErr, applicationErr, canceledErr, timeoutErr, panicErr bool
		attempts                                                       int
	}{
		{
			name:           "activity error is not retried",
			activity:       func() error { return keeltemporal.NewActivityError("failed", errors.New("cause"), "detail") },
			activityErr:    true,
			applicationErr: true,
			attempts:       1,
		},
		{
			name:           "other error is retried",
			activity:       func() error { return errors.New("failed") },
			applicationErr: true,
			attempts:       2,
		},
		{
			// the SDK wraps it in an application error, as nobody requested the cancellation
			name:           "canceled",
			activity:       func() error { return temporal.NewCanceledError() },
			applicationErr: true,
			canceledErr:    true,
			attempts:       1,
		},
		{
			name:       "timeout",
			activity:   func() error { return temporal.NewTimeoutError(enums.TIMEOUT_TYPE_START_TO_CLOSE, nil) }, //nolint:nosnakecase
			timeoutErr: true,
			attempts:   2,
		},
		{
			name:     "panic",
			activity: func() error { panic("failed") },
			panicErr: true,
			attempts: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var (
				suite    testsuite.WorkflowTestSuite
				attempts int
				err      error
			)

			suite.SetLogger(keeltemporal.NewLogger(zap.NewNop()))

			env := suite.NewTestWorkflowEnvironment()
			env.RegisterActivityWithOptions(func(context.Context) error {
				attempts++
				return tt.activity()
			}, activity.RegisterOptions{Name: "test"})
			env.ExecuteWorkflow(func(ctx workflow.Context) error {
				ctx = keeltemporal.WithActivityOptions(ctx,
					keeltemporal.ActivityOptionsWithStartToCloseTimeout(time.Minute),
					keeltemporal.ActivityOptionsWithRetryPolicy(&temporal.RetryPolicy{MaximumAttempts: 2}),
				)
				err = workflow.ExecuteActivity(ctx, "test").Get(ctx, nil)

				return nil
			})
			require.NoError(t, env.GetWorkflowError())
			require.Error(t, err)

			assert.Equal(t, tt.attempts, attempts)
			assert.Equal(t, tt.activityErr, keeltemporal.IsActivityError(err), "activity error")
			assert.Equal(t, tt.applicationErr, keeltemporal.IsApplicationError(err, nil), "application error")
			assert.Equal(t, tt.canceledErr, keeltemporal.IsCanceledError(err, nil), "canceled error")
			assert.Equal(t, tt.timeoutErr, keeltemporal.IsTimeoutError(err, nil), "timeout error")
			assert.Equal(t, tt.panicErr, keeltemporal.IsPanicError(err, nil), "panic error")

			if tt.activityErr {
				var detail string

				applicationErr := keeltemporal.AsApplicationError(err)
				require.NoError(t, applicationErr.Details(&detail))
				assert.Equal(t, "detail", detail)
				assert.ErrorContains(t, applicationErr, "cause")
			}
		})
	}

	assert.False(t, keeltemporal.IsActivityError(nil))
	assert.False(t, keeltemporal.IsPanicError(nil, nil))
}
