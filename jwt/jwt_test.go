package jwt_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/foomo/keel/jwt"
	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
