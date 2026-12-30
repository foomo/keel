package jwt_test

import (
	"maps"
	"testing"

	gojwt "github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/foomo/keel/jwt"
)

func TestDefaultKeyFunc(t *testing.T) {
	t.Parallel()

	private := newPrivateKey(t)
	publicPEM, _ := encodeKey(t, private)
	inst := jwt.New(jwt.NewKey("current", &private.PublicKey, private))

	tests := []struct {
		name   string
		method gojwt.SigningMethod
		header map[string]any
		key    any
	}{
		// the public key is known to everybody
		{name: "hs256 with public key", method: gojwt.SigningMethodHS256, header: map[string]any{"kid": "current"}, key: []byte(publicPEM)},
		{name: "none", method: gojwt.SigningMethodNone, header: map[string]any{"kid": "current"}, key: gojwt.UnsafeAllowNoneSignatureType},
		{name: "rs512", method: gojwt.SigningMethodRS512, header: map[string]any{"kid": "current"}, key: private},
		{name: "unknown key id", method: gojwt.SigningMethodRS256, header: map[string]any{"kid": "unknown"}, key: private},
		{name: "missing key id", method: gojwt.SigningMethodRS256, key: private},
		{name: "invalid key id", method: gojwt.SigningMethodRS256, header: map[string]any{"kid": 1}, key: private},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			token := gojwt.New(tt.method)
			maps.Copy(token.Header, tt.header)

			signed, err := token.SignedString(tt.key)
			require.NoError(t, err)

			// unverifiable means the key function rejected the token, not the signature check
			parsed, err := inst.ParseWithClaims(signed, &gojwt.RegisteredClaims{})
			require.ErrorIs(t, err, gojwt.ErrTokenUnverifiable)
			assert.False(t, parsed != nil && parsed.Valid)
		})
	}
}
