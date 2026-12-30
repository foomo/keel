package jwt_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/foomo/keel/jwt"
)

func TestNewRegisteredClaimsWithLifetime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		opts   []jwt.RegisteredClaimsOption
		offset time.Duration
	}{
		{name: "default offset", offset: 30 * time.Second},
		{name: "custom offset", opts: []jwt.RegisteredClaimsOption{jwt.WithOffset(time.Minute)}, offset: time.Minute},
		{name: "no offset", opts: []jwt.RegisteredClaimsOption{jwt.WithOffset(0)}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// the clock stands still inside the bubble
			synctest.Test(t, func(t *testing.T) {
				issuedAt := time.Now().Add(-tt.offset)

				claims := jwt.NewRegisteredClaims(tt.opts...)
				assert.Equal(t, issuedAt, claims.IssuedAt.Time)
				assert.Equal(t, issuedAt, claims.NotBefore.Time)
				assert.Nil(t, claims.ExpiresAt)

				claims = jwt.NewRegisteredClaimsWithLifetime(time.Hour, tt.opts...)
				assert.Equal(t, issuedAt, claims.IssuedAt.Time)
				assert.Equal(t, issuedAt, claims.NotBefore.Time)
				assert.Equal(t, issuedAt.Add(time.Hour), claims.ExpiresAt.Time)
			})
		})
	}
}
