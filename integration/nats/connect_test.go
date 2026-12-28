package nats_test

import (
	"context"
	"testing"
	"time"

	testingx "github.com/foomo/go/testing"
	keelnats "github.com/foomo/keel/integration/nats"
	"github.com/foomo/keel/integration/nats/service"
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
