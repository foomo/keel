package httputils_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	httputils "github.com/foomo/keel/utils/net/http"
)

func TestHashBasicAuthPassword(t *testing.T) {
	t.Parallel()

	hash, err := httputils.HashBasicAuthPassword([]byte("secret"))
	require.NoError(t, err)

	require.NoError(t, bcrypt.CompareHashAndPassword(hash, []byte("secret")))
	require.ErrorIs(t, bcrypt.CompareHashAndPassword(hash, []byte("other")), bcrypt.ErrMismatchedHashAndPassword)
}
