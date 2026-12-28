package jetstream_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/foomo/keel/net/stream/jetstream"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func startNATS(t *testing.T, port int) (*server.Server, int) {
	t.Helper()

	srv, err := server.NewServer(&server.Options{
		Host:      "127.0.0.1",
		Port:      port,
		NoLog:     true,
		NoSigs:    true,
		JetStream: true,
		StoreDir:  t.TempDir(),
	})
	require.NoError(t, err)

	srv.Start()
	require.True(t, srv.ReadyForConnections(5*time.Second))
	t.Cleanup(srv.Shutdown)

	addr, ok := srv.Addr().(*net.TCPAddr)
	require.True(t, ok)

	return srv, addr.Port
}

// TestStream_reconnect asserts a stream keeps a single connection and can publish
// if the server restarts without its data.
func TestStream_reconnect(t *testing.T) {
	t.Parallel()

	srv, port := startNATS(t, server.RANDOM_PORT)

	stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
		jetstream.WithConfig(&nats.StreamConfig{Subjects: []string{"demo"}}),
		jetstream.WithReconnectTimeout(50*time.Millisecond),
		jetstream.WithReconnectMaxRetries(100),
	)
	require.NoError(t, err)

	conn := stream.Conn()

	for range 3 {
		srv.Shutdown()
		srv.WaitForShutdown()
		srv, _ = startNATS(t, port)

		require.Eventually(t, func() bool {
			_, err := stream.Publisher("demo").PublishMsg("test")
			return err == nil
		}, 10*time.Second, 50*time.Millisecond, "stream must be usable after a restart")
		assert.Equal(t, 1, srv.NumClients())
		assert.Same(t, conn, stream.Conn())
	}

	stream.Close()
	assert.Eventually(t, func() bool { return srv.NumClients() == 0 }, 5*time.Second, 10*time.Millisecond)
}

// flakyDialer dials like [net.Dialer] while up and closes its connections on the
// way down.
type flakyDialer struct {
	mu   sync.Mutex
	down bool
	conn net.Conn
}

func (d *flakyDialer) Dial(network, address string) (net.Conn, error) {
	d.mu.Lock()
	defer d.mu.Unlock()

	if d.down {
		return nil, errors.New("network is down")
	}

	conn, err := net.Dial(network, address) //nolint:noctx // signature of nats.CustomDialer
	d.conn = conn

	return conn, err
}

func (d *flakyDialer) setDown(down bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.down = down
	if down {
		_ = d.conn.Close()
	}
}

// TestStream_reconnectSubscription asserts the default reconnect settings restore
// the connection before the server deletes the consumer of a non-durable
// subscription.
func TestStream_reconnectSubscription(t *testing.T) {
	t.Parallel()

	_, port := startNATS(t, server.RANDOM_PORT)
	dialer := &flakyDialer{}

	stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
		jetstream.WithConfig(&nats.StreamConfig{Subjects: []string{"demo"}}),
		jetstream.WithNatsOptions(nats.SetCustomDialer(dialer)),
	)
	require.NoError(t, err)

	defer stream.Close()

	received := make(chan struct{}, 1)

	_, err = stream.JS().Subscribe("demo", func(*nats.Msg) { received <- struct{}{} })
	require.NoError(t, err)

	// longer than the immediate first attempt
	dialer.setDown(true)
	time.Sleep(time.Second)
	dialer.setDown(false)

	require.Eventually(t, stream.Conn().IsConnected, 20*time.Second, 10*time.Millisecond)

	_, err = stream.Publisher("demo").PublishMsg("test")
	require.NoError(t, err)

	select {
	case <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("subscription must receive messages after a short network break")
	}
}

// TestStream_reconnectUserHandlers asserts NATS handlers set by the user run in
// addition to the recovery of the stream.
func TestStream_reconnectUserHandlers(t *testing.T) {
	t.Parallel()

	srv, port := startNATS(t, server.RANDOM_PORT)
	reconnected, closed, failed := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)

	stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
		jetstream.WithConfig(&nats.StreamConfig{Subjects: []string{"demo"}}),
		jetstream.WithReconnectTimeout(50*time.Millisecond),
		jetstream.WithReconnectMaxRetries(50),
		jetstream.WithReconnectFailedHandler(func(error) { failed <- struct{}{} }),
		jetstream.WithNatsOptions(
			nats.ReconnectHandler(func(*nats.Conn) { reconnected <- struct{}{} }),
			nats.ClosedHandler(func(*nats.Conn) { closed <- struct{}{} }),
		),
	)
	require.NoError(t, err)

	defer stream.Close()

	wait := func(ch <-chan struct{}, msg string) {
		t.Helper()

		select {
		case <-ch:
		case <-time.After(10 * time.Second):
			t.Fatal(msg)
		}
	}

	// restart without data
	srv.Shutdown()
	srv.WaitForShutdown()
	srv, _ = startNATS(t, port)

	wait(reconnected, "reconnect handler of the user was not called")

	_, err = stream.Publisher("demo").PublishMsg("test")
	require.NoError(t, err, "stream must be configured again")

	srv.Shutdown()

	wait(closed, "closed handler of the user was not called")
	wait(failed, "reconnect failed handler was not called")
}

// TestStream_reconnectFailed asserts the handler is called once all reconnect
// attempts failed, but not if the stream is closed.
func TestStream_reconnectFailed(t *testing.T) {
	t.Parallel()

	newStream := func(port int, failed chan<- error) *jetstream.Stream {
		stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
			jetstream.WithReconnectTimeout(10*time.Millisecond),
			jetstream.WithReconnectMaxRetries(2),
			jetstream.WithReconnectFailedHandler(func(err error) { failed <- err }),
		)
		require.NoError(t, err)

		return stream
	}

	srv, port := startNATS(t, server.RANDOM_PORT)

	closed := make(chan error, 1)
	newStream(port, closed).Close()

	failed := make(chan error, 1)
	stream := newStream(port, failed)

	defer stream.Close()

	srv.Shutdown()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	select {
	case err := <-failed:
		require.ErrorIs(t, err, nats.ErrNoServers)
	case <-ctx.Done():
		t.Fatal("handler was not called")
	}

	assert.Empty(t, closed)
}
