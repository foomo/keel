package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	keelhttp "github.com/foomo/keel/net/http"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func TestBasicAuth(t *testing.T) {
	t.Parallel()

	hash := func(password string) []byte {
		value, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
		require.NoError(t, err)

		return value
	}

	auth := middleware.BasicAuth("alice", hash("secret"))

	tests := []struct {
		name       string
		middleware keelhttp.Middleware
		header     bool
		username   string
		password   string
		wantRealm  string // empty if access is granted
	}{
		{name: "valid", middleware: auth, header: true, username: "alice", password: "secret"},
		{name: "wrong user", middleware: auth, header: true, username: "bob", password: "secret", wantRealm: "Restricted"},
		{name: "wrong password", middleware: auth, header: true, username: "alice", password: "wrong", wantRealm: "Restricted"},
		{name: "missing", middleware: auth, wantRealm: "Restricted"},
		{name: "blank user", middleware: auth, header: true, username: " ", password: "secret", wantRealm: "Restricted"},
		{name: "blank password", middleware: auth, header: true, username: "alice", password: " ", wantRealm: "Restricted"},
		{
			name:       "empty configured credentials",
			middleware: middleware.BasicAuth("", hash("")),
			header:     true,
			wantRealm:  "Restricted",
		},
		{
			name:       "custom realm missing",
			middleware: middleware.BasicAuth("alice", hash("secret"), middleware.BasicAuthWithRealm("admin")),
			wantRealm:  "admin",
		},
		{
			name:       "custom realm escaped",
			middleware: middleware.BasicAuth("alice", hash("secret"), middleware.BasicAuthWithRealm(`My "App", a\b`)),
			wantRealm:  `My \"App\", a\\b`,
		},
		{
			name:       "custom realm invalid",
			middleware: middleware.BasicAuth("alice", hash("secret"), middleware.BasicAuthWithRealm("admin")),
			header:     true,
			username:   "alice",
			password:   "wrong",
			wantRealm:  "admin",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			if tt.header {
				r.SetBasicAuth(tt.username, tt.password)
			}

			rec := httptest.NewRecorder()
			seen := serve(tt.middleware, rec, r)
			challenge := rec.Header().Get(keelhttp.HeaderWWWAuthenticate)

			if tt.wantRealm == "" {
				assert.NotNil(t, seen)
				assert.Equal(t, http.StatusOK, rec.Code)
				assert.Empty(t, challenge)

				return
			}

			assert.Nil(t, seen)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
			assert.Equal(t, `Basic realm="`+tt.wantRealm+`"`, challenge)
		})
	}
}
