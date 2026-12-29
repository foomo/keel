package keel_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/foomo/keel"
	"github.com/stretchr/testify/require"
)

// closerCall records a testCloser call and the state of its context.
type closerCall struct {
	name        string
	err         error
	hasDeadline bool
}

// testCloser implements interfaces.ErrorCloserWithContext and reports its calls.
type testCloser struct {
	name  string
	calls chan<- closerCall
	// block waits for the context to be done before reporting
	block bool
	// gate, if set, is waited for after reporting
	gate <-chan struct{}
	err  error
}

func (c *testCloser) Close(ctx context.Context) error {
	if c.block {
		<-ctx.Done()
	}

	_, hasDeadline := ctx.Deadline()
	c.calls <- closerCall{name: c.name, err: ctx.Err(), hasDeadline: hasDeadline}

	if c.gate != nil {
		<-c.gate
	}

	return c.err
}

// closerService is a [keel.Service] that does nothing but report its Close.
type closerService struct {
	testCloser
}

func (s *closerService) Start(_ context.Context) error { return nil }

// testConn is a fake connection closer.
type testConn struct {
	closed atomic.Bool
}

func (c *testConn) Close() {
	c.closed.Store(true)
}

// testConnService is a [keel.Service] that uses conn like a subscription: its
// Close fails if conn is already closed, and Start returns that error.
type testConnService struct {
	conn *testConn
	stop chan error
}

func newTestConnService(conn *testConn) *testConnService {
	return &testConnService{conn: conn, stop: make(chan error, 1)}
}

func (s *testConnService) Name() string { return "conn-service" }

func (s *testConnService) Start(_ context.Context) error {
	return <-s.stop
}

func (s *testConnService) Close(_ context.Context) error {
	var err error
	if s.conn.closed.Load() {
		err = errors.New("connection closed")
	}

	s.stop <- err

	return err
}

type httpResult struct {
	statusCode int
	err        error
}

// recordCloser implements interfaces.ErrorCloserWithContext and records calls.
type recordCloser struct {
	closed atomic.Bool
}

func (c *recordCloser) Close(_ context.Context) error {
	c.closed.Store(true)
	return nil
}

func httpGet(ctx context.Context, url string) httpResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return httpResult{err: err}
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return httpResult{err: err}
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	return httpResult{statusCode: resp.StatusCode}
}

// startServer runs the server and returns a channel closed once Run returned.
// The server is shut down on cleanup in case the test did not stop it.
func startServer(t *testing.T, svr *keel.Server) <-chan struct{} {
	t.Helper()

	done := make(chan struct{})

	go func() {
		defer close(done)

		svr.Run()
	}()

	t.Cleanup(func() {
		svr.ShutdownCancel()()
		receive(t, done, "server did not stop on cleanup")
	})

	return done
}

func requireEventuallyStatus(t *testing.T, url string, statusCode int) {
	t.Helper()

	require.Eventually(t, func() bool {
		res := httpGet(t.Context(), url)
		return res.err == nil && res.statusCode == statusCode
	}, 5*time.Second, 10*time.Millisecond, "%s did not respond with %d", url, statusCode)
}

// receive returns the next value of ch, failing t if none arrives in time.
func receive[T any](t *testing.T, ch <-chan T, msg string) T {
	t.Helper()

	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal(msg)
	}

	var zero T

	return zero
}
