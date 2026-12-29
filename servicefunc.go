package keel

import (
	"context"
)

// ServiceFunc adapts a function to the [Service] interface. It is not a closer
// and its context is not canceled by a graceful shutdown, so a function that runs
// until shutdown must wait for [Server.ShutdownContext]; otherwise [Server.Run]
// never returns. Use [Server.AddGoRoutine] for a function that is stopped through
// its context.
type ServiceFunc func(ctx context.Context) error

// Start calls fn(ctx).
func (fn ServiceFunc) Start(ctx context.Context) error {
	return fn(ctx)
}
