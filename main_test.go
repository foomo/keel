package keel_test

import (
	"testing"

	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m,
		// the watcher only notices Close after its one second sleep
		goleak.IgnoreAnyFunction("github.com/foomo/keel.(*ServiceEnabler).watch.func1"),
	)
}
