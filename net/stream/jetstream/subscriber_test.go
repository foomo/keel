package jetstream_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/foomo/keel/net/stream/jetstream"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestSubscriber asserts published messages reach each kind of subscription.
func TestSubscriber(t *testing.T) {
	t.Parallel()

	_, port := startNATS(t, server.RANDOM_PORT)

	stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
		jetstream.WithConfig(&nats.StreamConfig{Subjects: []string{"ns.>", "other.>"}}),
		jetstream.WithNamespace("ns"),
	)
	require.NoError(t, err)

	defer stream.Close()

	receive := func(t *testing.T, messages <-chan string) string {
		t.Helper()

		select {
		case msg := <-messages:
			return msg
		case <-time.After(5 * time.Second):
			t.Fatal("no message received")
			return ""
		}
	}

	// quiet asserts no further message arrives
	quiet := func(t *testing.T, messages <-chan string) {
		t.Helper()

		select {
		case msg := <-messages:
			t.Errorf("unexpected message: %s", msg)
		case <-time.After(300 * time.Millisecond):
		}
	}

	t.Run("subscribe", func(t *testing.T) {
		pub := stream.Publisher("subscribe")
		sub := stream.Subscriber("subscribe", jetstream.SubscriberWithSubOpts(nats.AckWait(time.Minute)))

		assert.Equal(t, "ns.subscribe", pub.Subject())
		assert.Equal(t, "ns.subscribe", sub.Subject())

		messages := make(chan string, 10)
		subscription, err := sub.Subscribe(func(_ context.Context, _ *zap.Logger, msg *nats.Msg) error {
			var v string
			if err := sub.Unmarshal(msg, &v); err != nil {
				return err
			}

			messages <- v

			// only logged
			return errors.New("failed")
		})
		require.NoError(t, err)

		info, err := subscription.ConsumerInfo()
		require.NoError(t, err)
		assert.Equal(t, time.Minute, info.Config.AckWait)

		_, err = pub.PublishMsg("sync")
		require.NoError(t, err)
		assert.Equal(t, "sync", receive(t, messages))

		future, err := pub.PublishMsgAsync("async")
		require.NoError(t, err)
		assert.Equal(t, "async", receive(t, messages))

		select {
		case <-future.Ok():
		case err := <-future.Err():
			t.Errorf("failed to publish: %v", err)
		case <-time.After(5 * time.Second):
			t.Error("message is not acknowledged")
		}

		// both messages are acknowledged despite the error, so none is delivered again
		require.Eventually(t, func() bool {
			info, err := subscription.ConsumerInfo()
			return err == nil && info.AckFloor.Consumer == 2 && info.NumAckPending == 0
		}, 5*time.Second, 10*time.Millisecond)
		assert.Empty(t, messages)
	})

	t.Run("queue subscribe", func(t *testing.T) {
		pub := stream.Publisher("queue")
		sub := stream.Subscriber("queue")
		messages := make(chan string, 10)

		for range 2 {
			_, err := sub.QueueSubscribe("group", func(_ context.Context, _ *zap.Logger, msg *nats.Msg) error {
				messages <- string(msg.Data)
				return nil
			})
			require.NoError(t, err)
		}

		for i := range 4 {
			_, err := pub.PublishMsg(i)
			require.NoError(t, err)
		}

		// each message is handled by one member only
		var received []string
		for range 4 {
			received = append(received, receive(t, messages))
		}

		assert.ElementsMatch(t, []string{"0", "1", "2", "3"}, received)
		quiet(t, messages)
	})

	t.Run("chan subscribe", func(t *testing.T) {
		messages := make(chan *nats.Msg, 1)
		_, err := stream.Subscriber("chan").ChanSubscribe(messages)
		require.NoError(t, err)

		_, err = stream.Publisher("chan").PublishMsg("message")
		require.NoError(t, err)

		select {
		case msg := <-messages:
			assert.JSONEq(t, `"message"`, string(msg.Data))
		case <-time.After(5 * time.Second):
			t.Fatal("no message received")
		}
	})

	t.Run("namespace and encoding", func(t *testing.T) {
		sub := stream.Subscriber("encoding",
			jetstream.SubscriberWithNamespace("other"),
			jetstream.SubscriberWithUnmarshal(func(data []byte, v any) error {
				return json.Unmarshal(data[1:], v)
			}),
		)
		assert.Equal(t, "other.encoding", sub.Subject())

		var v string
		require.NoError(t, sub.Unmarshal(&nats.Msg{Data: []byte(`#"message"`)}, &v))
		assert.Equal(t, "message", v)

		errMarshal := errors.New("failed")
		pub := stream.Publisher("encoding", jetstream.PublisherWithMarshal(func(any) ([]byte, error) { return nil, errMarshal }))

		_, err := pub.PublishMsg("message")
		require.ErrorIs(t, err, errMarshal)
		_, err = pub.PublishMsgAsync("message")
		require.ErrorIs(t, err, errMarshal)
	})
}
