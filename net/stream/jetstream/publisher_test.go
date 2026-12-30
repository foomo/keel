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

// TestOptions_notShared asserts the options of one call are not overwritten by the
// next one. A message published concurrently would get the wrong message ID and be
// dropped as a duplicate.
func TestOptions_notShared(t *testing.T) {
	t.Parallel()

	stream := new(jetstream.Stream)

	// several options leave spare capacity in the slice of the defaults
	pubOpt := jetstream.PublisherWithPubOpts(nats.AckWait(1))
	pub := stream.Publisher("options", pubOpt, pubOpt, pubOpt)

	pubOpts := pub.PubOpts(nats.AckWait(2))
	pub.PubOpts(nats.AckWait(3))
	assert.Equal(t, []nats.PubOpt{nats.AckWait(1), nats.AckWait(1), nats.AckWait(1), nats.AckWait(2)}, pubOpts)

	subOpt := jetstream.SubscriberWithSubOpts(nats.AckWait(1))
	sub := stream.Subscriber("options", subOpt, subOpt, subOpt)

	subOpts := sub.SubOpts(nats.AckWait(2))
	sub.SubOpts(nats.AckWait(3))
	assert.Equal(t, []nats.SubOpt{nats.AckWait(1), nats.AckWait(1), nats.AckWait(1), nats.AckWait(2)}, subOpts)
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
