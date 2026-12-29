package keel_test

import (
	"context"
	"fmt"

	"github.com/foomo/keel"
	"go.uber.org/zap"
)

func Example() {
	svr := keel.NewServer(
		keel.WithLogger(zap.NewNop()),
	)

	svr.AddGoRoutine("worker", func(ctx context.Context, _ *zap.Logger) error {
		fmt.Println("working")

		// a signal such as SIGTERM has the same effect
		svr.ShutdownCancel()()

		<-ctx.Done()
		fmt.Println("stopping")

		return nil
	})

	svr.Run()
	fmt.Println("stopped")
	// Output:
	// working
	// stopping
	// stopped
}
