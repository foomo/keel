package gotsrpc

import (
	"context"
	"sync"
)

// GoRPCClientService runs a [GoRPCClient] for the lifetime of a service.
type GoRPCClientService struct {
	client GoRPCClient
	done   chan struct{}
	once   sync.Once
}

// NewGoRPCClientService returns a service wrapping client.
func NewGoRPCClientService(client GoRPCClient) *GoRPCClientService {
	return &GoRPCClientService{
		client: client,
		done:   make(chan struct{}),
	}
}

// Start starts the client and blocks until ctx is canceled or [GoRPCClientService.Close]
// is called, then stops the client and returns nil.
func (s *GoRPCClientService) Start(ctx context.Context) error {
	s.client.Start()

	select {
	case <-ctx.Done():
	case <-s.done:
	}

	s.client.Stop()

	return nil
}

// Close stops the service. A [GoRPCClientService.Start] called afterwards returns at once, so
// the service cannot be restarted. It always returns nil and may be called more
// than once.
func (s *GoRPCClientService) Close(ctx context.Context) error {
	s.once.Do(func() { close(s.done) })

	return nil
}
