package keelpostgres_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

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

// TestNew_closeOnError asserts a failed connection attempt leaves no background
// goroutines of the database.
//
//nolint:paralleltest // counts goroutines
func TestNew_closeOnError(t *testing.T) {
	before := runtime.NumGoroutine()

	for range 5 {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		_, err := keelpostgres.New(ctx, "postgres://127.0.0.1:1/test?sslmode=disable")

		cancel()

		if err == nil {
			t.Fatal("expected an error")
		}
	}

	// goroutines need a moment to end
	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines: %d before, %d after", before, runtime.NumGoroutine())
		}

		time.Sleep(10 * time.Millisecond)
	}
}
