package keelmongo_test

import (
	"context"
	"testing"
	"time"

	testingx "github.com/foomo/go/testing"
	tagx "github.com/foomo/go/testing/tag"
	keelmongo "github.com/foomo/keel/persistence/mongo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	mongocontainer "github.com/testcontainers/testcontainers-go/modules/mongodb"
)

// TestDistributedRWLock_expired asserts expired locks no longer block, and that
// removing them keeps all locks that are still valid.
func TestDistributedRWLock_expired(t *testing.T) {
	t.Parallel()
	testingx.Tags(t, tagx.Docker)

	ctx := t.Context()

	container, err := mongocontainer.Run(ctx, "mongo:8")
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.WithoutCancel(ctx)) })

	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	persistor, err := keelmongo.New(ctx, uri+"test")
	require.NoError(t, err)

	const expiry = 1500 * time.Millisecond

	newLock := func(t *testing.T, resource string, ttl time.Duration) *keelmongo.DistributedRWLock {
		t.Helper()

		lock, err := keelmongo.NewDistributedRWLock(persistor, keelmongo.DistributedRWLockConfig{ //nolint:contextcheck
			CollectionName: "locks",
			ResourceName:   resource,
			SharedTTL:      ttl,
			ExclusiveTTL:   ttl,
			DrainWait:      10 * time.Millisecond,
			DrainTimeout:   100 * time.Millisecond,
		})
		require.NoError(t, err)
		require.NoError(t, lock.CreateIndexes(ctx))

		return lock
	}

	t.Run("exclusive after expired shared", func(t *testing.T) {
		lock := newLock(t, "shared", time.Second)

		ok, err := lock.AcquireShared(ctx, "crashed")
		require.NoError(t, err)
		require.True(t, ok)
		time.Sleep(expiry)

		ok, err = lock.AcquireExclusive(ctx, "next")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("shared after expired exclusive", func(t *testing.T) {
		lock := newLock(t, "exclusive", time.Second)

		ok, err := lock.AcquireExclusive(ctx, "crashed")
		require.NoError(t, err)
		require.True(t, ok)
		time.Sleep(expiry)

		ok, err = lock.AcquireShared(ctx, "next")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("keeps valid shared lock of same resource", func(t *testing.T) {
		ok, err := newLock(t, "mixed", time.Second).AcquireShared(ctx, "crashed")
		require.NoError(t, err)
		require.True(t, ok)

		lock := newLock(t, "mixed", time.Minute)

		ok, err = lock.AcquireShared(ctx, "running")
		require.NoError(t, err)
		require.True(t, ok)
		time.Sleep(expiry)

		ok, err = lock.AcquireExclusive(ctx, "next")
		require.NoError(t, err)
		assert.False(t, ok)

		require.NoError(t, lock.Release(ctx, "running"))

		ok, err = lock.AcquireExclusive(ctx, "next")
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("keeps valid lock of other resource with same lock id", func(t *testing.T) {
		expired := newLock(t, "a", time.Second)
		valid := newLock(t, "b", time.Minute)

		ok, err := expired.AcquireShared(ctx, "worker-1")
		require.NoError(t, err)
		require.True(t, ok)

		ok, err = valid.AcquireExclusive(ctx, "worker-1")
		require.NoError(t, err)
		require.True(t, ok)
		time.Sleep(expiry)

		ok, err = expired.AcquireExclusive(ctx, "worker-2")
		require.NoError(t, err)
		require.True(t, ok)

		ok, err = valid.AcquireShared(ctx, "worker-2")
		require.NoError(t, err)
		assert.False(t, ok, "the lock of worker-1 is still valid")
	})
}
