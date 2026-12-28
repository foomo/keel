package keelmongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	mongolock "github.com/foomo/mongo-lock"
)

// DistributedRWLock implements [keelpersistence.DistributedRWLock] on a
// MongoDB collection, acquiring shared and exclusive locks on one configured
// resource.
type DistributedRWLock struct {
	client       *mongolock.Client
	purger       mongolock.Purger
	resourceName string
	sharedTTL    uint
	exclusiveTTL uint
	drainWait    time.Duration
	drainTimeout time.Duration
}

// NewDistributedRWLock builds the lock on the configured collection of
// persistor. It returns an error if cfg lacks CollectionName or ResourceName.
//
// The lock's indexes are not created. Call [DistributedRWLock.CreateIndexes]
// before the first use: without its unique index the lock excludes nobody.
func NewDistributedRWLock(persistor *Persistor, cfg DistributedRWLockConfig) (*DistributedRWLock, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}

	col, err := persistor.Collection(cfg.CollectionName)
	if err != nil {
		return nil, fmt.Errorf("distributedreadwritelock: collection: %w", err)
	}

	client := mongolock.NewClient(col.Col())

	return &DistributedRWLock{
		client:       client,
		purger:       mongolock.NewPurger(client),
		resourceName: cfg.ResourceName,
		sharedTTL:    uint(cfg.SharedTTL.Seconds()),
		exclusiveTTL: uint(cfg.ExclusiveTTL.Seconds()),
		drainWait:    cfg.DrainWait,
		drainTimeout: cfg.DrainTimeout,
	}, nil
}

// CreateIndexes creates the indexes required by the lock collection.
func (l *DistributedRWLock) CreateIndexes(ctx context.Context) error {
	return l.client.CreateIndexes(ctx)
}

// AcquireShared takes a shared lock. It returns (false, nil) when the exclusive
// lock is held or lockID already holds a shared lock — the caller should reject
// the request — and (true, nil) on success. Multiple shared holders are allowed concurrently, each with its own
// lockID. If blocked, it removes expired locks from the collection and tries
// once more.
func (l *DistributedRWLock) AcquireShared(ctx context.Context, lockID string) (bool, error) {
	details := mongolock.LockDetails{TTL: l.sharedTTL}

	err := l.client.SLock(ctx, l.resourceName, lockID, details, -1)
	if errors.Is(err, mongolock.ErrAlreadyLocked) {
		if err := l.purge(ctx); err != nil {
			return false, err
		}

		err = l.client.SLock(ctx, l.resourceName, lockID, details, -1)
	}

	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, mongolock.ErrAlreadyLocked):
		return false, nil
	default:
		return false, fmt.Errorf("distributedreadwritelock: shared: %w", err)
	}
}

// AcquireExclusive takes the exclusive lock. It retries every DrainWait for up
// to DrainTimeout to let in-flight shared locks drain, then returns
// (false, nil) if still blocked so the caller skips this round. While blocked,
// it removes expired locks from the collection before each retry. It returns
// ctx.Err() if ctx is done while waiting.
func (l *DistributedRWLock) AcquireExclusive(ctx context.Context, lockID string) (bool, error) {
	deadline := time.Now().Add(l.drainTimeout)

	for {
		err := l.client.XLock(ctx, l.resourceName, lockID, mongolock.LockDetails{TTL: l.exclusiveTTL})
		if err == nil {
			return true, nil
		}

		if !errors.Is(err, mongolock.ErrAlreadyLocked) {
			return false, fmt.Errorf("distributedreadwritelock: exclusive: %w", err)
		}

		if time.Now().After(deadline) {
			return false, nil
		}

		if err := l.purge(ctx); err != nil {
			return false, err
		}

		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(l.drainWait):
		}
	}
}

// Release releases the lock held under lockID (shared or exclusive).
// It returns nil if no lock is held under lockID.
func (l *DistributedRWLock) Release(ctx context.Context, lockID string) error {
	if _, err := l.client.Unlock(ctx, lockID); err != nil {
		return fmt.Errorf("distributedreadwritelock: unlock: %w", err)
	}

	return nil
}

// purge removes expired locks from the collection. The lock client does not
// ignore them by itself: an expired shared lock blocks exclusive locks and an
// expired exclusive lock blocks shared ones.
func (l *DistributedRWLock) purge(ctx context.Context) error {
	if _, err := l.purger.Purge(ctx); err != nil {
		return fmt.Errorf("distributedreadwritelock: purge: %w", err)
	}

	return nil
}
