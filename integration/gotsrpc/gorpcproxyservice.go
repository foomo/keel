package gotsrpc

import (
	"context"
	"sync"
)

// GoRPCProxyService runs a [GoRPCProxy] for the lifetime of a service.
type GoRPCProxyService struct {
	proxy GoRPCProxy
	done  chan struct{}
	once  sync.Once
}

// NewGoRPCProxyService returns a service wrapping proxy.
func NewGoRPCProxyService(proxy GoRPCProxy) *GoRPCProxyService {
	return &GoRPCProxyService{
		proxy: proxy,
		done:  make(chan struct{}),
	}
}

// Start starts the proxy and blocks until ctx is canceled or [GoRPCProxyService.Close]
// is called, then stops the proxy and returns nil. If the proxy fails to start,
// its error is returned immediately.
func (s *GoRPCProxyService) Start(ctx context.Context) error {
	if err := s.proxy.Start(); err != nil {
		return err
	}

	select {
	case <-ctx.Done():
	case <-s.done:
	}

	s.proxy.Stop()

	return nil
}

// Close stops the service. A [GoRPCProxyService.Start] called afterwards returns at once, so
// the service cannot be restarted. It always returns nil and may be called more
// than once.
func (s *GoRPCProxyService) Close(ctx context.Context) error {
	s.once.Do(func() { close(s.done) })

	return nil
}
