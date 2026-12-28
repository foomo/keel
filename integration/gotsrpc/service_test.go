package gotsrpc_test

import (
	"context"
	"errors"
	"testing"

	"github.com/foomo/keel/integration/gotsrpc"
)

type service interface {
	Start(ctx context.Context) error
	Close(ctx context.Context) error
}

// client counts calls. It implements gotsrpc.GoRPCClient.
type client struct {
	started, stopped int
}

func (c *client) Start() { c.started++ }
func (c *client) Stop()  { c.stopped++ }

// proxy implements gotsrpc.GoRPCProxy.
type proxy struct {
	client

	err error
}

func (p *proxy) Start() error {
	p.client.Start()
	return p.err
}

// TestService_stop asserts a regular stop is not reported as an error, whether
// the service is closed while running, before it starts, or by its context.
func TestService_stop(t *testing.T) {
	t.Parallel()

	services := map[string]func() (service, *client){
		"client": func() (service, *client) {
			c := &client{}
			return gotsrpc.NewGoRPCClientService(c), c
		},
		"proxy": func() (service, *client) {
			p := &proxy{}
			return gotsrpc.NewGoRPCProxyService(p), &p.client
		},
	}

	stops := map[string]func(t *testing.T, s service) error{
		"close while running": func(t *testing.T, s service) error {
			t.Helper()

			done := make(chan error, 1)

			go func() { done <- s.Start(t.Context()) }()

			// closing twice must not panic
			return errors.Join(s.Close(t.Context()), s.Close(t.Context()), <-done)
		},
		"close before start": func(t *testing.T, s service) error {
			t.Helper()
			return errors.Join(s.Close(t.Context()), s.Start(t.Context()))
		},
		"context canceled": func(t *testing.T, s service) error {
			t.Helper()

			ctx, cancel := context.WithCancel(t.Context())
			cancel()

			return s.Start(ctx)
		},
	}

	for serviceName, newService := range services {
		for stopName, stop := range stops {
			t.Run(serviceName+" "+stopName, func(t *testing.T) {
				t.Parallel()

				s, c := newService()
				if err := stop(t, s); err != nil {
					t.Errorf("unexpected error: %v", err)
				}

				if c.started != 1 || c.stopped != 1 {
					t.Errorf("started %d and stopped %d times, want 1", c.started, c.stopped)
				}
			})
		}
	}
}

// TestGoRPCProxyService_startError asserts a start error is returned.
func TestGoRPCProxyService_startError(t *testing.T) {
	t.Parallel()

	want := errors.New("fail")

	if err := gotsrpc.NewGoRPCProxyService(&proxy{err: want}).Start(t.Context()); !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
}
