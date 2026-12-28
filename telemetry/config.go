package telemetry

import (
	"runtime/debug"
	"sync"
)

// Name is the instrumentation scope name used by [Tracer] and [Meter].
// DefaultServiceName is the service name used by [NewProfiler] when
// OTEL_SERVICE_NAME is unset.
var (
	Name               = "github.com/foomo/keel/telemetry"
	DefaultServiceName = "undefined"
)

// modulePath is the path of the keel module in the build info.
const modulePath = "github.com/foomo/keel"

// Version returns the keel module version for use as the OTel
// instrumentation scope version. It is resolved once from the build info and
// is empty if unavailable.
var Version = sync.OnceValue(func() string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}

	return moduleVersion(bi)
})

// moduleVersion returns the version of the keel module in bi, or an empty string
// if bi does not contain it.
func moduleVersion(bi *debug.BuildInfo) string {
	if bi.Main.Path == modulePath {
		return bi.Main.Version
	}

	for _, d := range bi.Deps {
		if d.Path == modulePath {
			return d.Version
		}
	}

	return ""
}
