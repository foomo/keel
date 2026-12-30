package keelpostgres_test

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	testingx "github.com/foomo/go/testing"
	tagx "github.com/foomo/go/testing/tag"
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

// TestPersistor asserts connecting, the init statement and the lookup of tables.
func TestPersistor(t *testing.T) {
	t.Parallel()
	testingx.Tags(t, tagx.Docker)

	ctx := t.Context()
	dns := startPostgres(t)

	p, err := keelpostgres.New(ctx, dns, keelpostgres.WithInit("create table first (id int); create table second (id int)"))
	if err != nil {
		t.Fatalf("failed to connect with init statement: %v", err)
	}

	for name, expected := range map[string]bool{"first": true, "second": true, "missing": false, "": false} {
		if exists, err := p.TableExists(ctx, name); err != nil {
			t.Errorf("table %q: %v", name, err)
		} else if exists != expected {
			t.Errorf("table %q exists: %t, expected %t", name, exists, expected)
		}
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()

	if _, err := p.TableExists(canceled, "first"); err == nil {
		t.Error("expected an error of a failed query, not a missing table")
	}

	// the tables exist already
	if _, err := keelpostgres.New(ctx, dns, keelpostgres.WithInit("create table first (id int)")); err == nil {
		t.Error("expected the error of the init statement")
	}

	// the failed call must not leave its connection open
	var connections int
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if err := p.DB().QueryRowContext(ctx, "select count(*) from pg_stat_activity where client_addr is not null").Scan(&connections); err != nil {
			t.Fatal(err)
		}

		if connections == 1 {
			break
		} else if time.Now().After(deadline) {
			t.Errorf("open connections: %d, expected 1", connections)
			break
		}
	}

	if err := p.Close(); err != nil {
		t.Errorf("failed to close: %v", err)
	}

	if err := p.Ping(ctx); err == nil {
		t.Error("expected an error after close")
	}
}

// startPostgres starts a PostgreSQL container, which is removed after the test,
// and returns its connection string. It uses the docker command to keep the
// dependencies of a container library out of this module.
func startPostgres(t *testing.T) string {
	t.Helper()

	docker := func(ctx context.Context, args ...string) string {
		out, err := exec.CommandContext(ctx, "docker", args...).Output()
		if err != nil {
			t.Fatalf("docker %s: %v", args[0], err)
		}

		return strings.TrimSpace(string(out))
	}

	id := docker(t.Context(), "run", "--detach", "--rm", "--env", "POSTGRES_PASSWORD=test", "--publish", "127.0.0.1::5432", "postgres:17-alpine")
	t.Cleanup(func() { docker(context.WithoutCancel(t.Context()), "rm", "--force", "--volumes", id) })

	dns := "postgres://postgres:test@" + docker(t.Context(), "port", id, "5432/tcp") + "/postgres?sslmode=disable"

	// the port is open before the database accepts connections
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(100 * time.Millisecond) {
		p, err := keelpostgres.New(t.Context(), dns)
		if err == nil {
			_ = p.Close()
			return dns
		} else if time.Now().After(deadline) {
			t.Fatalf("postgres is not ready: %v", err)
		}
	}
}
