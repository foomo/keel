package keelmongo_test

import (
	"errors"
	"testing"
	"time"

	testingx "github.com/foomo/go/testing"
	tagx "github.com/foomo/go/testing/tag"
	keelpersistence "github.com/foomo/keel/persistence"
	keelmongo "github.com/foomo/keel/persistence/mongo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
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

type plainEntity struct {
	ID   string `bson:"id"`
	Name string `bson:"name"`
}

func (e *plainEntity) GetID() string   { return e.ID }
func (e *plainEntity) SetID(id string) { e.ID = id }

type timestampedEntity struct {
	ID        string    `bson:"id"`
	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
}

func (e *timestampedEntity) GetID() string            { return e.ID }
func (e *timestampedEntity) SetID(id string)          { e.ID = id }
func (e *timestampedEntity) GetCreatedAt() time.Time  { return e.CreatedAt }
func (e *timestampedEntity) SetCreatedAt(t time.Time) { e.CreatedAt = t }
func (e *timestampedEntity) GetUpdatedAt() time.Time  { return e.UpdatedAt }
func (e *timestampedEntity) SetUpdatedAt(t time.Time) { e.UpdatedAt = t }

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

// TestCollection asserts the behavior of all reads and writes besides
// [keelmongo.Collection.Upsert] with a version. The subtests share one database
// and use a collection each.
func TestCollection(t *testing.T) {
	t.Parallel()
	testingx.Tags(t, tagx.Docker)

	ctx := t.Context()
	persistor := newPersistor(t)

	newCollection := func(t *testing.T, name string, opts ...keelmongo.CollectionOption) *keelmongo.Collection {
		t.Helper()

		col, err := persistor.Collection(name, opts...)
		require.NoError(t, err)

		return col
	}

	uniqueID := keelmongo.CollectionWithIndexes(mongo.IndexModel{
		Keys:    bson.D{{Key: "id", Value: 1}},
		Options: options.Index().SetName("id").SetUnique(true),
	})

	t.Run("upsert many versioned", func(t *testing.T) {
		col := newCollection(t, "upsert_many_versioned")

		stored := func() []versionedEntity {
			var res []versionedEntity
			require.NoError(t, col.Find(ctx, bson.D{}, &res, options.Find().SetSort(bson.M{"id": 1})))

			return res
		}

		a := &versionedEntity{ID: "a", Name: "first"}
		require.NoError(t, col.UpsertMany(ctx, []keelmongo.Entity{a}))

		outdated := *a

		// updates and inserts in the same batch
		a.Name = "second"
		b := &versionedEntity{ID: "b", Name: "first"}
		require.NoError(t, col.UpsertMany(ctx, []keelmongo.Entity{a, b}))
		assert.Equal(t, []versionedEntity{
			{ID: "a", Name: "second", Version: 2},
			{ID: "b", Name: "first", Version: 1},
		}, stored())

		// an outdated entity is rejected, the others are still written
		outdated.Name = "outdated"
		b.Name = "second"
		require.ErrorIs(t, col.UpsertMany(ctx, []keelmongo.Entity{&outdated, b}), keelpersistence.ErrDirtyWrite)
		assert.Equal(t, []versionedEntity{
			{ID: "a", Name: "second", Version: 2},
			{ID: "b", Name: "second", Version: 2},
		}, stored())
	})

	t.Run("upsert unversioned", func(t *testing.T) {
		col := newCollection(t, "upsert_unversioned")

		require.NoError(t, col.Upsert(ctx, "a", &plainEntity{ID: "a", Name: "first"}))
		require.NoError(t, col.Upsert(ctx, "a", &plainEntity{ID: "a", Name: "second"}))
		require.NoError(t, col.UpsertMany(ctx, []keelmongo.Entity{
			&plainEntity{ID: "a", Name: "third"},
			&plainEntity{ID: "b", Name: "first"},
		}))

		var res []plainEntity
		require.NoError(t, col.Find(ctx, bson.D{}, &res, options.Find().SetSort(bson.M{"id": 1})))
		assert.Equal(t, []plainEntity{{ID: "a", Name: "third"}, {ID: "b", Name: "first"}}, res)
	})

	t.Run("insert", func(t *testing.T) {
		col := newCollection(t, "insert", uniqueID)

		require.NoError(t, col.Insert(ctx, &versionedEntity{ID: "a"}))
		require.NoError(t, col.InsertMany(ctx, []keelmongo.Entity{&versionedEntity{ID: "b"}, &versionedEntity{ID: "c"}}))

		var res []versionedEntity
		require.NoError(t, col.Find(ctx, bson.D{}, &res, options.Find().SetSort(bson.M{"id": 1})))
		assert.Equal(t, []versionedEntity{{ID: "a", Version: 1}, {ID: "b", Version: 1}, {ID: "c", Version: 1}}, res)

		assert.True(t, mongo.IsDuplicateKeyError(col.Insert(ctx, &versionedEntity{ID: "a"})))
		assert.True(t, mongo.IsDuplicateKeyError(col.InsertMany(ctx, []keelmongo.Entity{&versionedEntity{ID: "a"}})))
	})

	t.Run("invalid entities", func(t *testing.T) {
		col := newCollection(t, "invalid_entities")

		valid := &plainEntity{ID: "a"}

		for name, entity := range map[string]keelmongo.Entity{"nil": nil, "empty id": &plainEntity{}} {
			require.Error(t, col.Insert(ctx, entity), name)
			require.Error(t, col.InsertMany(ctx, []keelmongo.Entity{valid, entity}), name)
			require.Error(t, col.UpsertMany(ctx, []keelmongo.Entity{valid, entity}), name)
		}

		require.Error(t, col.Upsert(ctx, "a", nil))
		require.Error(t, col.Upsert(ctx, "", valid))

		// a batch with an invalid entity writes nothing
		count, err := col.CountAll(ctx)
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("timestamps", func(t *testing.T) {
		col := newCollection(t, "timestamps")

		writes := map[string]func(e *timestampedEntity) error{
			"upsert":      func(e *timestampedEntity) error { return col.Upsert(ctx, e.ID, e) },
			"upsert many": func(e *timestampedEntity) error { return col.UpsertMany(ctx, []keelmongo.Entity{e}) },
			"insert":      func(e *timestampedEntity) error { return col.Insert(ctx, e) },
			"insert many": func(e *timestampedEntity) error { return col.InsertMany(ctx, []keelmongo.Entity{e}) },
		}
		created := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)

		for name, write := range writes {
			before := time.Now().Truncate(time.Millisecond)

			require.NoError(t, write(&timestampedEntity{ID: name + " new"}), name)
			require.NoError(t, write(&timestampedEntity{
				ID:        name + " existing",
				CreatedAt: created,
				UpdatedAt: created,
			}), name)

			var res timestampedEntity

			require.NoError(t, col.Get(ctx, name+" new", &res), name)
			assert.False(t, res.CreatedAt.Before(before), name)
			assert.Equal(t, res.CreatedAt, res.UpdatedAt, name)

			require.NoError(t, col.Get(ctx, name+" existing", &res), name)
			assert.True(t, res.CreatedAt.Equal(created), name)
			assert.False(t, res.UpdatedAt.Before(before), name)
		}
	})

	t.Run("get, exists and delete", func(t *testing.T) {
		col := newCollection(t, "get_exists_delete")
		require.NoError(t, col.InsertMany(ctx, []keelmongo.Entity{&plainEntity{ID: "a", Name: "a"}, &plainEntity{ID: "b"}}))

		var res plainEntity
		require.NoError(t, col.Get(ctx, "a", &res))
		assert.Equal(t, plainEntity{ID: "a", Name: "a"}, res)

		exists, err := col.Exists(ctx, "a")
		require.NoError(t, err)
		assert.True(t, exists)

		require.NoError(t, col.Delete(ctx, "a"))

		// a is deleted, an empty id never matches
		for _, id := range []string{"a", ""} {
			require.ErrorIs(t, col.Get(ctx, id, &res), keelpersistence.ErrNotFound)
			require.ErrorIs(t, col.Delete(ctx, id), keelpersistence.ErrNotFound)

			exists, err = col.Exists(ctx, id)
			require.NoError(t, err)
			assert.False(t, exists)
		}

		count, err := col.CountAll(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count, "b is kept")
	})

	t.Run("iterate and aggregate", func(t *testing.T) {
		col := newCollection(t, "iterate_aggregate")
		require.NoError(t, col.InsertMany(ctx, []keelmongo.Entity{
			&plainEntity{ID: "a", Name: "x"}, &plainEntity{ID: "b", Name: "x"}, &plainEntity{ID: "c", Name: "y"},
		}))

		filter := bson.D{{Key: "name", Value: "x"}}
		pipeline := mongo.Pipeline{{{Key: "$match", Value: filter}}, {{Key: "$sort", Value: bson.M{"id": 1}}}}

		var res []plainEntity
		require.NoError(t, col.Aggregate(ctx, pipeline, &res))
		assert.Equal(t, []plainEntity{{ID: "a", Name: "x"}, {ID: "b", Name: "x"}}, res)

		iterates := map[string]func(handler keelmongo.IterateHandlerFn) error{
			"find": func(handler keelmongo.IterateHandlerFn) error {
				return col.FindIterate(ctx, filter, handler, options.Find().SetSort(bson.M{"id": 1}))
			},
			"aggregate": func(handler keelmongo.IterateHandlerFn) error {
				return col.AggregateIterate(ctx, pipeline, handler)
			},
		}
		errStop := errors.New("stop")

		for name, iterate := range iterates {
			var ids []string

			handler := func(decode keelmongo.DecodeFn) error {
				var e plainEntity
				if err := decode(&e); err != nil {
					return err
				}

				ids = append(ids, e.ID)

				return nil
			}
			require.NoError(t, iterate(handler), name)
			assert.Equal(t, []string{"a", "b"}, ids, name)

			// the first handler error ends the iteration
			var calls int

			require.ErrorIs(t, iterate(func(keelmongo.DecodeFn) error {
				calls++
				return errStop
			}), errStop, name)
			assert.Equal(t, 1, calls, name)
		}
	})
}
