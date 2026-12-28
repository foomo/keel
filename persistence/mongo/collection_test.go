package keelmongo_test

import (
	"testing"

	testingx "github.com/foomo/go/testing"
	tagx "github.com/foomo/go/testing/tag"
	keelpersistence "github.com/foomo/keel/persistence"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type versionedEntity struct {
	ID      string `bson:"id"`
	Name    string `bson:"name"`
	Version uint32 `bson:"version"`
}

func (e *versionedEntity) GetID() string      { return e.ID }
func (e *versionedEntity) SetID(id string)    { e.ID = id }
func (e *versionedEntity) GetVersion() uint32 { return e.Version }
func (e *versionedEntity) IncreaseVersion() uint32 {
	e.Version++
	return e.Version
}

// TestCollection_Upsert_version asserts each write increments the version by one
// and a write with an outdated version is rejected.
func TestCollection_Upsert_version(t *testing.T) {
	t.Parallel()
	testingx.Tags(t, tagx.Docker)

	ctx := t.Context()

	col, err := newPersistor(t).Collection("entities")
	require.NoError(t, err)

	stored := func() versionedEntity {
		var e versionedEntity
		require.NoError(t, col.Col().FindOne(ctx, bson.M{"id": "a"}).Decode(&e))

		return e
	}

	entity := &versionedEntity{ID: "a", Name: "first"}
	require.NoError(t, col.Upsert(ctx, "a", entity))
	assert.Equal(t, versionedEntity{ID: "a", Name: "first", Version: 1}, stored())

	outdated := *entity

	entity.Name = "second"
	require.NoError(t, col.Upsert(ctx, "a", entity))
	assert.Equal(t, versionedEntity{ID: "a", Name: "second", Version: 2}, stored())

	outdated.Name = "outdated"
	require.ErrorIs(t, col.Upsert(ctx, "a", &outdated), keelpersistence.ErrDirtyWrite)
	assert.Equal(t, versionedEntity{ID: "a", Name: "second", Version: 2}, stored())
}
