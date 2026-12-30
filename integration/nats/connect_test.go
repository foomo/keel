package nats_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/foomo/go/options"
	testingx "github.com/foomo/go/testing"
	keelnats "github.com/foomo/keel/integration/nats"
	"github.com/foomo/keel/integration/nats/service"
	"github.com/foomo/opentelemetry-go/semconv/natsconv"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/spf13/viper"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	noopmetric "go.opentelemetry.io/otel/metric/noop"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type testRuntime struct {
	ctx          context.Context
	l            *zap.Logger
	meter        metric.Meter
	closers      []any
	finalClosers []any
}

func (r *testRuntime) Logger() *zap.Logger      { return r.l }
func (r *testRuntime) Config() *viper.Viper     { return viper.New() }
func (r *testRuntime) Context() context.Context { return r.ctx }
func (r *testRuntime) Meter() metric.Meter      { return r.meter }
func (r *testRuntime) Tracer() trace.Tracer     { return noop.NewTracerProvider().Tracer("") }
func (r *testRuntime) AddCloser(c any)          { r.closers = append(r.closers, c) }
func (r *testRuntime) AddClosers(cs ...any)     { r.closers = append(r.closers, cs...) }
func (r *testRuntime) AddFinalCloser(c any)     { r.finalClosers = append(r.finalClosers, c) }
func (r *testRuntime) AddFinalClosers(cs ...any) {
	r.finalClosers = append(r.finalClosers, cs...)
}

// startServer starts an embedded server, which is closed after the test.
func startServer(t *testing.T, port int, opts ...options.Option[*server.Options]) *service.EmbeddedServer {
	t.Helper()

	srv, err := service.NewEmbeddedServer(
		service.EmbeddedServerWithPort(port),
		service.EmbeddedServerWithHost("localhost"),
		service.EmbeddedServerWithNatsOptions(opts...),
	)
	require.NoError(t, err)

	go func() { _ = srv.Start(t.Context()) }()

	t.Cleanup(func() { _ = srv.Close(context.WithoutCancel(t.Context())) })

	require.True(t, srv.Server().ReadyForConnections(5*time.Second))

	return srv
}

// observe returns a runtime together with its logs and a function that sums the
// data points of a counter by the value of an attribute.
func observe(t *testing.T) (*testRuntime, *observer.ObservedLogs, func(name string, key attribute.Key) map[string]int64) {
	t.Helper()

	reader := sdkmetric.NewManualReader()
	core, logs := observer.New(zap.DebugLevel)
	rt := &testRuntime{
		ctx:   t.Context(),
		l:     zap.New(core),
		meter: sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"),
	}

	return rt, logs, func(name string, key attribute.Key) map[string]int64 {
		var rm metricdata.ResourceMetrics
		require.NoError(t, reader.Collect(context.WithoutCancel(t.Context()), &rm))

		counts := map[string]int64{}

		for _, sm := range rm.ScopeMetrics {
			for _, m := range sm.Metrics {
				if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == name {
					for _, dp := range sum.DataPoints {
						v, _ := dp.Attributes.Value(key)
						counts[v.AsString()] += dp.Value
					}
				}
			}
		}

		return counts
	}
}

// TestConnect_disconnectServerAttrs asserts that the disconnect metric and log
// carry the server address although the connection is no longer connected.
func TestConnect_disconnectServerAttrs(t *testing.T) {
	t.Parallel()

	srv, err := service.NewEmbeddedServer(
		service.EmbeddedServerWithPort(testingx.FreePort(t)),
		service.EmbeddedServerWithHost("localhost"),
	)
	require.NoError(t, err)

	go func() { _ = srv.Start(t.Context()) }()

	require.True(t, srv.Server().ReadyForConnections(5*time.Second))

	reader := sdkmetric.NewManualReader()
	core, logs := observer.New(zap.DebugLevel)
	rt := &testRuntime{
		ctx:   t.Context(),
		l:     zap.New(core),
		meter: sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"),
	}

	conn, err := keelnats.Connect(rt, srv.ClientURL())
	require.NoError(t, err)
	t.Cleanup(conn.Close)

	require.NoError(t, srv.Close(t.Context()))

	require.Eventually(t, func() bool {
		return logs.FilterMessage("disconnected").Len() > 0
	}, 5*time.Second, 10*time.Millisecond)

	assert.Equal(t, "localhost", logs.FilterMessage("disconnected").All()[0].ContextMap()["server_address"])

	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))

	var addr attribute.Value

	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if sum, ok := m.Data.(metricdata.Sum[int64]); ok && m.Name == "nats.client.disconnects" {
				addr, _ = sum.DataPoints[0].Attributes.Value(semconv.ServerAddressKey)
			}
		}
	}

	assert.Equal(t, "localhost", addr.AsString())
}

// TestConnect_drainOnClose asserts the registered closer drains the
// connection: a message being handled when shutdown starts is finished and its
// reply is delivered before the connection closes.
func TestConnect_drainOnClose(t *testing.T) {
	t.Parallel()

	srv, err := service.NewEmbeddedServer(
		service.EmbeddedServerWithPort(testingx.FreePort(t)),
		service.EmbeddedServerWithHost("localhost"),
	)
	require.NoError(t, err)

	go func() { _ = srv.Start(t.Context()) }()

	t.Cleanup(func() { _ = srv.Close(context.WithoutCancel(t.Context())) })

	require.True(t, srv.Server().ReadyForConnections(5*time.Second))

	rt := &testRuntime{
		ctx:   t.Context(),
		l:     zap.NewNop(),
		meter: noopmetric.NewMeterProvider().Meter("test"),
	}

	conn, err := keelnats.Connect(rt, srv.ClientURL())
	require.NoError(t, err)
	require.Empty(t, rt.closers)
	require.Len(t, rt.finalClosers, 1)

	closer, ok := rt.finalClosers[0].(interface {
		Close(ctx context.Context) error
	})
	require.True(t, ok, "closer must take the shutdown context")

	entered := make(chan struct{})

	_, err = conn.Subscribe("drain", func(msg *nats.Msg) {
		close(entered)
		time.Sleep(200 * time.Millisecond)
		assert.False(t, conn.IsClosed(), "connection must not close while a message is handled")
		assert.NoError(t, msg.Respond([]byte("done")))
	})
	require.NoError(t, err)
	// the requester uses another connection, so the server must know the subscription
	require.NoError(t, conn.Flush())

	requester, err := nats.Connect(srv.ClientURL())
	require.NoError(t, err)
	t.Cleanup(requester.Close)

	reply := make(chan *nats.Msg, 1)

	go func() {
		msg, err := requester.Request("drain", nil, 5*time.Second)
		assert.NoError(t, err)

		reply <- msg
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("message was not handled")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	require.NoError(t, closer.Close(ctx))
	require.True(t, conn.IsClosed())

	select {
	case msg := <-reply:
		require.NotNil(t, msg)
		assert.Equal(t, "done", string(msg.Data))
	case <-time.After(5 * time.Second):
		t.Fatal("reply was not delivered")
	}
}

// TestConnect_reconnect asserts the connection is restored after a restart of the
// server, also with a user option that disables reconnecting.
func TestConnect_reconnect(t *testing.T) {
	t.Parallel()

	port := testingx.FreePort(t)
	srv := startServer(t, port)
	rt, logs, count := observe(t)

	conn, err := keelnats.Connect(rt, srv.ClientURL(), nats.MaxReconnects(0))
	require.NoError(t, err)
	t.Cleanup(conn.Close)

	require.NoError(t, srv.Close(t.Context()))
	require.Eventually(t, func() bool { return !conn.IsConnected() }, 5*time.Second, 10*time.Millisecond)

	startServer(t, port)
	require.Eventually(t, func() bool {
		return logs.FilterMessage("reconnected").Len() > 0
	}, 10*time.Second, 10*time.Millisecond)

	assert.True(t, conn.IsConnected())
	assert.Equal(t, map[string]int64{"localhost": 1}, count("nats.client.reconnects", semconv.ServerAddressKey))
}

// TestConnect_asyncErrors asserts async errors are logged and counted by kind.
func TestConnect_asyncErrors(t *testing.T) {
	t.Parallel()

	srv := startServer(t, testingx.FreePort(t), func(o *server.Options) {
		o.Users = []*server.User{{Username: "test", Password: "test", Permissions: &server.Permissions{
			Subscribe: &server.SubjectPermission{Deny: []string{"denied"}},
		}}}
	})
	rt, logs, count := observe(t)

	conn, err := keelnats.Connect(rt, srv.ClientURL(), nats.UserInfo("test", "test"))
	require.NoError(t, err)
	t.Cleanup(conn.Close)

	// reported by the server
	_, err = conn.SubscribeSync("denied")
	require.NoError(t, err)

	// reported by the client: nobody reads the messages
	slow, err := conn.SubscribeSync("slow")
	require.NoError(t, err)
	require.NoError(t, slow.SetPendingLimits(1, -1))

	for range 3 {
		require.NoError(t, conn.Publish("slow", nil))
	}

	require.NoError(t, conn.Flush())
	require.Eventually(t, func() bool {
		return logs.FilterMessage("async error").Len() == 2
	}, 5*time.Second, 10*time.Millisecond)

	// these need an expired or revoked user, so call the handler directly
	for _, err := range []error{nats.ErrAuthExpired, nats.ErrAuthRevoked, errors.New("unknown")} {
		conn.Opts.AsyncErrorCB(conn, nil, fmt.Errorf("wrapped: %w", err))
	}

	expected := map[string]int64{
		string(natsconv.AsyncErrorKindPermissionViolation): 1,
		string(natsconv.AsyncErrorKindSlowConsumer):        1,
		string(natsconv.AsyncErrorKindAuthExpired):         1,
		string(natsconv.AsyncErrorKindAuthRevoked):         1,
		string(natsconv.AsyncErrorKindOther):               1,
	}
	assert.Equal(t, expected, count("nats.client.async_errors", "nats.client.error.kind"))

	logged := map[string]int64{}

	for _, entry := range logs.FilterMessage("async error").All() {
		kind, _ := entry.ContextMap()["error_type"].(string)
		logged[kind]++
	}

	assert.Equal(t, expected, logged)
}

// TestConnect_closeTimeout asserts the closer gives up draining when the shutdown
// context is done, and closes the connection nevertheless.
func TestConnect_closeTimeout(t *testing.T) {
	t.Parallel()

	srv := startServer(t, testingx.FreePort(t))
	rt, _, _ := observe(t)

	conn, err := keelnats.Connect(rt, srv.ClientURL())
	require.NoError(t, err)

	closer, ok := rt.finalClosers[0].(interface {
		Close(ctx context.Context) error
	})
	require.True(t, ok)

	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)

	_, err = conn.Subscribe("blocked", func(*nats.Msg) {
		close(entered)
		<-release
	})
	require.NoError(t, err)
	require.NoError(t, conn.Publish("blocked", nil))

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("message was not handled")
	}

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	require.ErrorIs(t, closer.Close(ctx), context.DeadlineExceeded)
	assert.True(t, conn.IsClosed())

	// closing again is no failure
	require.NoError(t, closer.Close(t.Context()))
}
