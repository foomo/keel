package keel

import (
	"context"
)

// Service is a unit of work run by a [Server]. Start is called with the server
// context, which is not canceled by a graceful shutdown, and is expected to
// block until the service has stopped; a returned error other than
// [net/http.ErrServerClosed] fails the server. Services typically also
// implement a closer interface (see [IsCloser]) so they are stopped on graceful
// shutdown.
type Service interface {
	// Start runs the service until it is stopped.
	Start(ctx context.Context) error
}
