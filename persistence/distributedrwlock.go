package keelpersistence

import (
	"context"
)

// DistributedRWLock coordinates shared and exclusive holders of a single
// cluster-wide resource. Any number of shared holders may hold the lock
// concurrently, while an exclusive holder excludes all others.
//
// AcquireShared and AcquireExclusive return (true, nil) on success and
// (false, nil) when blocked by another holder. Implementations may wait for the
// holder before giving up. A non-nil error indicates a backend failure or that
// ctx is done.
//
// See github.com/foomo/keel/persistence/mongo for a MongoDB implementation.
type DistributedRWLock interface {
	// AcquireShared takes a shared lock under lockID. It is blocked by an
	// exclusive holder.
	AcquireShared(ctx context.Context, lockID string) (bool, error)
	// AcquireExclusive takes the exclusive lock under lockID. It is blocked by
	// any other holder, shared or exclusive.
	AcquireExclusive(ctx context.Context, lockID string) (bool, error)
	// Release frees the lock held under lockID.
	Release(ctx context.Context, lockID string) error
}
