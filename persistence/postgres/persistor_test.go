package keelpostgres_test

import (
	"strings"
	"testing"

	keelpostgres "github.com/foomo/keel/persistence/postgres"
)

// TestNew_errorWithoutCredentials asserts errors about an invalid connection
// string do not contain the password.
func TestNew_errorWithoutCredentials(t *testing.T) {
	t.Parallel()

	for _, uri := range []string{
		"postgres://user:s3cret@localhost:port/db",
		"postgres://user:s3cret/@localhost/db",
		"postgres://user:s3cret%zz@localhost/db",
		"host=localhost password=x s3cret",
	} {
		_, err := keelpostgres.New(t.Context(), uri)
		if err == nil {
			t.Fatalf("expected an error for %q", uri)
		}

		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error contains the password: %v", err)
		}
	}
}
