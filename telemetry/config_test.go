package telemetry_test

import (
	"runtime/debug"
	"testing"

	"github.com/foomo/keel/telemetry"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestModuleVersion asserts the version is found with the module path of the test
// binary, so it fails if the module is renamed without updating the lookup.
func TestModuleVersion(t *testing.T) {
	t.Parallel()

	bi, ok := debug.ReadBuildInfo()
	require.True(t, ok)

	keel := debug.Module{Path: bi.Main.Path, Version: "v1.2.3"}
	other := debug.Module{Path: "example.com/service", Version: "v9.9.9"}

	assert.Equal(t, "v1.2.3", telemetry.ModuleVersion(&debug.BuildInfo{Main: keel}))
	assert.Equal(t, "v1.2.3", telemetry.ModuleVersion(&debug.BuildInfo{Main: other, Deps: []*debug.Module{&other, &keel}}))
	assert.Empty(t, telemetry.ModuleVersion(&debug.BuildInfo{Main: other}))
}
