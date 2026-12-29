package jwt_test

import (
	"crypto/rand"
	"crypto/rsa"
	"fmt"
	"testing"

	"github.com/foomo/keel/jwt"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ExampleNew() {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}

	inst := jwt.New(jwt.NewKey("current", &private.PublicKey, private))

	signed, err := inst.GetSignedToken(gojwt.RegisteredClaims{Subject: "user"})
	if err != nil {
		panic(err)
	}

	var claims gojwt.RegisteredClaims
	if _, err := inst.ParseWithClaims(signed, &claims); err != nil {
		panic(err)
	}

	fmt.Println(claims.Subject)
	// Output: user
}

// TestWithDeprecatedKeys rotates a key: tokens of the old key stay valid while
// it is deprecated, new tokens are signed with the current key.
func TestWithDeprecatedKeys(t *testing.T) {
	t.Parallel()

	oldPrivate, newPrivate := newPrivateKey(t), newPrivateKey(t)
	oldKey := jwt.NewKey("old", &oldPrivate.PublicKey, oldPrivate)
	newKey := jwt.NewKey("new", &newPrivate.PublicKey, newPrivate)

	oldToken, err := jwt.New(oldKey).GetSignedToken(gojwt.RegisteredClaims{Subject: "subject"})
	require.NoError(t, err)

	rotated := jwt.New(newKey, jwt.WithDeprecatedKeys(jwt.NewKey("old", &oldPrivate.PublicKey, nil)))

	var claims gojwt.RegisteredClaims

	_, err = rotated.ParseWithClaims(oldToken, &claims)
	require.NoError(t, err)
	assert.Equal(t, "subject", claims.Subject)

	newToken, err := rotated.GetSignedToken(gojwt.RegisteredClaims{})
	require.NoError(t, err)

	_, err = jwt.New(newKey).ParseWithClaims(newToken, &gojwt.RegisteredClaims{})
	require.NoError(t, err)

	// the old key is no longer accepted once it is removed
	_, err = jwt.New(newKey).ParseWithClaims(oldToken, &gojwt.RegisteredClaims{})
	require.ErrorIs(t, err, gojwt.ErrTokenUnverifiable)
}

func TestJWT_GetSignedToken(t *testing.T) {
	t.Parallel()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	t.Run("with private key", func(t *testing.T) {
		t.Parallel()

		inst := jwt.New(jwt.NewKey("test", &key.PublicKey, key))

		signed, err := inst.GetSignedToken(gojwt.RegisteredClaims{Subject: "subject"})
		require.NoError(t, err)

		var claims gojwt.RegisteredClaims

		token, err := inst.ParseWithClaims(signed, &claims)
		require.NoError(t, err)
		assert.True(t, token.Valid)
		assert.Equal(t, "subject", claims.Subject)
	})

	t.Run("without private key", func(t *testing.T) {
		t.Parallel()

		inst := jwt.New(jwt.NewKey("test", &key.PublicKey, nil))

		signed, err := inst.GetSignedToken(gojwt.RegisteredClaims{})
		require.ErrorIs(t, err, gojwt.ErrInvalidKey)
		assert.Empty(t, signed)
	})
}
