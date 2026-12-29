package keeltest

import (
	"context"
)

// Service is a service managed by a [Server].
type Service interface {
	// URL returns the address the service is reachable at once started.
	URL() string
	// Name returns the name [Server.GetService] finds the service by.
	Name() string
	// Start starts the service and returns once it is reachable. It must not
	// block, as [Server.Start] starts services one after the other.
	Start(ctx context.Context) error
	// Close stops the service. It is also called if Start failed.
	Close(ctx context.Context) error
}
