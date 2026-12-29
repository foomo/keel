package keelmongo

import "time"

// Entity is a document identified by a string ID stored in the "id" field.
type Entity interface {
	// SetID sets the ID.
	SetID(id string)
	// GetID returns the ID. Inserts and bulk writes fail if it is empty.
	GetID() string
}

// EntityWithVersion is implemented by entities that use optimistic locking.
// The version is stored in the "version" field and IncreaseVersion
// increments it before each write.
type EntityWithVersion interface {
	// GetVersion returns the version, which is zero for an entity that has not been
	// stored yet.
	GetVersion() uint32
	// IncreaseVersion increments the version by one and returns the result.
	IncreaseVersion() uint32
}

// EntityWithTimestamps is implemented by entities whose creation and update
// times are maintained on write. The creation time is only set if zero.
type EntityWithTimestamps interface {
	// SetCreatedAt sets the creation time.
	SetCreatedAt(t time.Time)
	// GetCreatedAt returns the creation time, which is zero if it is not set.
	GetCreatedAt() time.Time
	// SetUpdatedAt sets the time of the last update.
	SetUpdatedAt(t time.Time)
	// GetUpdatedAt returns the time of the last update.
	GetUpdatedAt() time.Time
}
