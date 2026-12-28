package jetstream_test

import (
	"context"
	"fmt"
	"net"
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

// TestStream_reconnect asserts a stream keeps a single connection and working
// subscriptions if the server restarts without its data.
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
