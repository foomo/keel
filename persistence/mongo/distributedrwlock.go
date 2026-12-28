package keelmongo

import (
	"context"
	"errors"
	"fmt"
	"time"

	mongolock "github.com/foomo/mongo-lock"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// DistributedRWLock implements [keelpersistence.DistributedRWLock] on a
// MongoDB collection, acquiring shared and exclusive locks on one configured
// resource.
type DistributedRWLock struct {
	client       *mongolock.Client
	collection   *mongo.Collection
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

	return &DistributedRWLock{
		client:       mongolock.NewClient(col.Col()),
		collection:   col.Col(),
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
// lockID. If blocked, it removes expired locks of the resource and, if there were
// any, tries once more.
func (l *DistributedRWLock) AcquireShared(ctx context.Context, lockID string) (bool, error) {
	details := mongolock.LockDetails{TTL: l.sharedTTL}

	err := l.client.SLock(ctx, l.resourceName, lockID, details, -1)
	if errors.Is(err, mongolock.ErrAlreadyLocked) {
		removed, errRemove := l.removeExpired(ctx)
		if errRemove != nil {
			return false, errRemove
		}

		if removed {
			err = l.client.SLock(ctx, l.resourceName, lockID, details, -1)
		}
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
// it removes expired locks of the resource before each retry. It returns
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

		if _, err := l.removeExpired(ctx); err != nil {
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
//
// It releases every lock held under lockID in the collection, also those on other
// resources. Use a different lockID for each resource.
func (l *DistributedRWLock) Release(ctx context.Context, lockID string) error {
	if _, err := l.client.Unlock(ctx, lockID); err != nil {
		return fmt.Errorf("distributedreadwritelock: unlock: %w", err)
	}

	return nil
}

// removeExpired removes the expired locks of the resource and reports whether
// there were any. The lock client does not ignore them by itself: an expired
// shared lock blocks exclusive locks and an expired exclusive lock blocks shared
// ones. [mongolock.Purger] is no alternative, because it also removes valid locks
// that share their lock id with an expired one.
func (l *DistributedRWLock) removeExpired(ctx context.Context) (bool, error) {
	now := time.Now()

	// locks without an expiry never expire; null sorts before any date
	expired := func(expiresAt string) bson.M {
		return bson.M{"$and": bson.A{
			bson.M{"$gt": bson.A{expiresAt, nil}},
			bson.M{"$lte": bson.A{expiresAt, now}},
		}}
	}

	result, err := l.collection.UpdateOne(ctx,
		bson.M{
			"resource": l.resourceName,
			"$or": bson.A{
				bson.M{"exclusive.expiresAt": bson.M{"$lte": now}},
				bson.M{"shared.locks.expiresAt": bson.M{"$lte": now}},
			},
		},
		// a pipeline keeps the list and the count of shared locks consistent
		mongo.Pipeline{
			{{Key: "$addFields", Value: bson.M{
				"exclusive": bson.M{"$cond": bson.A{
					expired("$exclusive.expiresAt"),
					bson.M{"$literal": bson.M{"acquired": false}},
					"$exclusive",
				}},
				"shared.locks": bson.M{"$filter": bson.M{
					"input": "$shared.locks",
					"as":    "lock",
					"cond":  bson.M{"$not": bson.A{expired("$$lock.expiresAt")}},
				}},
			}}},
			{{Key: "$addFields", Value: bson.M{"shared.count": bson.M{"$size": "$shared.locks"}}}},
		},
	)
	if err != nil {
		return false, fmt.Errorf("distributedreadwritelock: remove expired: %w", err)
	}

	return result.ModifiedCount > 0, nil
}
