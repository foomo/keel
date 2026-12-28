package keelmongo_test

import (
	"context"
	"testing"

	keelmongo "github.com/foomo/keel/persistence/mongo"
	"github.com/stretchr/testify/require"
	mongocontainer "github.com/testcontainers/testcontainers-go/modules/mongodb"
)

// newPersistor returns a persistor connected to a new MongoDB container, which is
// removed after the test.
func newPersistor(t *testing.T) *keelmongo.Persistor {
	t.Helper()

	ctx := t.Context()

	container, err := mongocontainer.Run(ctx, "mongo:8")
	require.NoError(t, err)
	t.Cleanup(func() { _ = container.Terminate(context.WithoutCancel(ctx)) })

	uri, err := container.ConnectionString(ctx)
	require.NoError(t, err)

	persistor, err := keelmongo.New(ctx, uri+"test")
	require.NoError(t, err)

	return persistor
}
