package jwt_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/foomo/keel/jwt"
)

func TestNewKeyFromFilenames(t *testing.T) {
	t.Parallel()

	private := newPrivateKey(t)
	publicPEM, privatePEM := encodeKey(t, private)
	publicFile := writeFile(t, publicPEM)
	privateFile := writeFile(t, privatePEM)
	invalidFile := writeFile(t, "invalid")
	missingFile := filepath.Join(t.TempDir(), "missing.pem")

	sum := sha256.Sum256([]byte(strings.TrimSpace(publicPEM)))
	id := hex.EncodeToString(sum[:])

	t.Run("key pair", func(t *testing.T) {
		t.Parallel()

		key, err := jwt.NewKeyFromFilenames(publicFile, privateFile)
		require.NoError(t, err)
		assert.Equal(t, id, key.ID)
		assert.True(t, private.PublicKey.Equal(key.Public))
		assert.True(t, private.Equal(key.Private))
	})

	t.Run("public key only", func(t *testing.T) {
		t.Parallel()

		key, err := jwt.NewKeyFromFilenames(publicFile, "")
		require.NoError(t, err)
		assert.True(t, private.PublicKey.Equal(key.Public))
		assert.Nil(t, key.Private)
	})

	t.Run("surrounding whitespace keeps the id", func(t *testing.T) {
		t.Parallel()

		key, err := jwt.NewKeyFromFilenames(writeFile(t, "\n"+publicPEM+"\n\n"), "")
		require.NoError(t, err)
		assert.Equal(t, id, key.ID)
	})

	t.Run("escaped newlines", func(t *testing.T) {
		t.Parallel()

		key, err := jwt.NewKeyFromFilenames(
			writeFile(t, strings.ReplaceAll(publicPEM, "\n", `\n`)),
			writeFile(t, strings.ReplaceAll(privatePEM, "\n", `\n`)),
		)
		require.NoError(t, err)
		assert.True(t, private.PublicKey.Equal(key.Public))
		assert.True(t, private.Equal(key.Private))
	})

	t.Run("missing file", func(t *testing.T) {
		t.Parallel()

		_, err := jwt.NewKeyFromFilenames(missingFile, privateFile)
		require.ErrorIs(t, err, os.ErrNotExist)

		_, err = jwt.NewKeyFromFilenames(publicFile, missingFile)
		require.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("invalid file", func(t *testing.T) {
		t.Parallel()

		_, err := jwt.NewKeyFromFilenames(invalidFile, privateFile)
		require.ErrorContains(t, err, invalidFile)

		_, err = jwt.NewKeyFromFilenames(publicFile, invalidFile)
		require.ErrorContains(t, err, invalidFile)
	})
}

func TestNewKeysFromFilenames(t *testing.T) {
	t.Parallel()

	current, deprecated := newPrivateKey(t), newPrivateKey(t)
	currentPublicPEM, currentPrivatePEM := encodeKey(t, current)
	deprecatedPublicPEM, _ := encodeKey(t, deprecated)
	currentPublic, currentPrivate := writeFile(t, currentPublicPEM), writeFile(t, currentPrivatePEM)
	deprecatedPublic := writeFile(t, deprecatedPublicPEM)
	missing := filepath.Join(t.TempDir(), "missing.pem")

	key, deprecatedKeys, err := jwt.NewKeysFromFilenames(currentPublic, currentPrivate, []string{deprecatedPublic})
	require.NoError(t, err)
	assert.True(t, current.Equal(key.Private))
	require.Len(t, deprecatedKeys, 1)
	assert.True(t, deprecated.PublicKey.Equal(deprecatedKeys[0].Public))
	assert.Nil(t, deprecatedKeys[0].Private)
	assert.NotEqual(t, key.ID, deprecatedKeys[0].ID)

	// a key that fails to load must not be dropped silently
	_, _, err = jwt.NewKeysFromFilenames(currentPublic, currentPrivate, []string{deprecatedPublic, missing})
	require.ErrorIs(t, err, os.ErrNotExist)

	_, _, err = jwt.NewKeysFromFilenames(missing, currentPrivate, nil)
	require.ErrorIs(t, err, os.ErrNotExist)
}

func newPrivateKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	return key
}

// encodeKey returns the PEM encoded public and private part of key.
func encodeKey(t *testing.T, key *rsa.PrivateKey) (string, string) {
	t.Helper()

	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)

	private, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))
}

func writeFile(t *testing.T, content string) string {
	t.Helper()

	name := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(name, []byte(content), 0o600))

	return name
}
