package nats_test

import (
	"testing"
	"time"

	testingx "github.com/foomo/go/testing"
	keelnats "github.com/foomo/keel/integration/nats"
	"github.com/foomo/opentelemetry-go/semconv/natsconv"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewJetStream asserts failed async publishes are logged and counted, and that
// options override the defaults.
func TestNewJetStream(t *testing.T) {
	t.Parallel()

	srv := startServer(t, testingx.FreePort(t), func(o *server.Options) {
		o.JetStream = true
		o.StoreDir = t.TempDir()
	})
	rt, logs, count := observe(t)

	conn, err := keelnats.Connect(rt, srv.ClientURL())
	require.NoError(t, err)
	t.Cleanup(conn.Close)

	js, err := keelnats.NewJetStream(rt, conn)
	require.NoError(t, err)
	assert.Equal(t, 5*time.Second, js.Options().DefaultTimeout)

	_, err = js.CreateStream(t.Context(), jetstream.StreamConfig{Name: "test", Subjects: []string{"known"}})
	require.NoError(t, err)

	_, err = js.PublishAsync("known", nil)
	require.NoError(t, err)
	// no stream stores this subject
	_, err = js.PublishAsync("unknown", nil)
	require.NoError(t, err)

	require.Eventually(t, func() bool {
		return logs.FilterMessage("publish async error").Len() > 0
	}, 5*time.Second, 10*time.Millisecond)

	entries := logs.FilterMessage("publish async error").All()
	require.Len(t, entries, 1)
	assert.Equal(t, "unknown", entries[0].ContextMap()["messaging_destination_name"])
	assert.Equal(t,
		map[string]int64{string(natsconv.AsyncErrorKindOther): 1},
		count("nats.client.async_errors", "nats.client.error.kind"),
	)

	failed := make(chan string, 1)
	custom, err := keelnats.NewJetStream(rt, conn,
		jetstream.WithDefaultTimeout(time.Second),
		jetstream.WithPublishAsyncErrHandler(func(_ jetstream.JetStream, msg *nats.Msg, _ error) {
			failed <- msg.Subject
		}),
	)
	require.NoError(t, err)
	assert.Equal(t, time.Second, custom.Options().DefaultTimeout)

	_, err = custom.PublishAsync("unknown", nil)
	require.NoError(t, err)

	select {
	case subject := <-failed:
		assert.Equal(t, "unknown", subject)
	case <-time.After(5 * time.Second):
		t.Fatal("custom handler was not called")
	}
}
