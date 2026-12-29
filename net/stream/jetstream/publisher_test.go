package jetstream_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/foomo/keel/net/stream/jetstream"
	"github.com/nats-io/nats-server/v2/server"
	"github.com/nats-io/nats.go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

// TestPublisher_header asserts a message ID is not carried over to the next
// message through the publisher's header, which would drop it as a duplicate.
func TestPublisher_header(t *testing.T) {
	t.Parallel()

	_, port := startNATS(t, server.RANDOM_PORT)

	stream, err := jetstream.New(zap.NewNop(), "test", fmt.Sprintf("nats://127.0.0.1:%d", port),
		jetstream.WithConfig(&nats.StreamConfig{Subjects: []string{"demo"}}),
	)
	require.NoError(t, err)

	defer stream.Close()

	pub := stream.Publisher("demo", jetstream.PublisherWithHeader(nats.Header{"App": []string{"test"}}))

	_, err = pub.PublishMsg("first", nats.MsgId("1"))
	require.NoError(t, err)

	ack, err := pub.PublishMsg("second")
	require.NoError(t, err)
	assert.False(t, ack.Duplicate)

	msg, err := stream.JS().GetLastMsg("test", "demo")
	require.NoError(t, err)
	assert.Equal(t, uint64(2), msg.Sequence)
	assert.Equal(t, nats.Header{"App": []string{"test"}}, msg.Header)
}

// TestStream_concurrent asserts publishers and subscribers can be created
// concurrently, also while they are listed.
func TestStream_concurrent(t *testing.T) {
	t.Parallel()

	var wg sync.WaitGroup

	for i := range 10 {
		wg.Go(func() {
			stream := new(jetstream.Stream)
			stream.Publisher(fmt.Sprintf("publisher-%d", i))
			stream.Subscriber(fmt.Sprintf("subscriber-%d", i))

			assert.Contains(t, jetstream.Readme(), fmt.Sprintf("subscriber-%d", i))
		})
	}

	wg.Wait()
}
