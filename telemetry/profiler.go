package telemetry

import (
	"context"
	"errors"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/foomo/keel/env"
	"github.com/foomo/keel/log"
	otelpyroscope "github.com/grafana/otel-profiling-go"
	"github.com/grafana/pyroscope-go"
	"go.opentelemetry.io/otel"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.uber.org/zap"
)

// profilerAddressKey is the environment variable the pyroscope client reads the
// server address from.
const profilerAddressKey = "PYROSCOPE_ADHOC_SERVER_ADDRESS"

// NewProfiler starts a pyroscope profiler named after the service and tagged
// with the pod name, service namespace and resource attributes. CPU and
// memory profiles are always collected; block, mutex and goroutine profiles
// are enabled with OTEL_PROFILE_BLOCK_ENABLED, OTEL_PROFILE_MUTEX_ENABLED and
// OTEL_PROFILE_GOROUTINES_ENABLED, with rates from OTEL_PROFILE_BLOCK_RATE and
// OTEL_PROFILE_MUTEX_FRACTION (default 5). It also wraps the global tracer
// provider so spans are linked to profiles.
//
// Profiles are uploaded to the server at PYROSCOPE_ADHOC_SERVER_ADDRESS, e.g.
// "http://pyroscope:4040". If it is not set, a warning is logged and nothing is
// uploaded. Failed uploads are logged as errors. The caller must call Stop on the
// returned profiler.
func NewProfiler(ctx context.Context) (*pyroscope.Profiler, error) {
	tags := map[string]string{}
	if v := os.Getenv("HOSTNAME"); v != "" {
		tags["pod"] = v
	}

	if v := os.Getenv("OTEL_SERVICE_NAMESPACE"); v != "" {
		tags["service_namespace"] = v
	}

	profileTypes := []pyroscope.ProfileType{
		// Default
		pyroscope.ProfileCPU,
		pyroscope.ProfileAllocObjects,
		pyroscope.ProfileAllocSpace,
		pyroscope.ProfileInuseObjects,
		pyroscope.ProfileInuseSpace,
	}

	if env.GetBool("OTEL_PROFILE_BLOCK_ENABLED", false) {
		runtime.SetBlockProfileRate(env.GetInt("OTEL_PROFILE_BLOCK_RATE", 5))

		profileTypes = append(profileTypes,
			pyroscope.ProfileBlockCount,
			pyroscope.ProfileBlockDuration,
		)
	}

	if env.GetBool("OTEL_PROFILE_MUTEX_ENABLED", false) {
		runtime.SetMutexProfileFraction(env.GetInt("OTEL_PROFILE_MUTEX_FRACTION", 5))

		profileTypes = append(profileTypes,
			pyroscope.ProfileMutexCount,
			pyroscope.ProfileMutexDuration,
		)
	}

	if env.GetBool("OTEL_PROFILE_GOROUTINES_ENABLED", false) {
		profileTypes = append(profileTypes,
			pyroscope.ProfileGoroutines,
		)
	}

	resource, err := NewResource(ctx)
	if err != nil {
		return nil, err
	}

	name := env.Get("OTEL_SERVICE_NAME", DefaultServiceName)

	for _, attr := range resource.Attributes() {
		var key string

		switch attr.Key {
		case "service.name":
			name = attr.Value.String()
			continue
		case semconv.VCSRefHeadRevisionKey:
			key = "service_git_ref"
		case semconv.VCSRepositoryURLFullKey:
			key = "service_repository"
		case "vcs.repository.path":
			key = "service_root_path"
		default:
			key = strings.ReplaceAll(string(attr.Key), ".", "_")
		}

		tags[key] = attr.Value.String()
	}

	// without a logger the client drops all errors
	var l pyroscope.Logger

	if address := env.Get(profilerAddressKey, ""); address == "" {
		log.Logger().Warn("pyroscope profiles are not uploaded: " + profilerAddressKey + " is not set")
	} else if _, err := url.Parse(address); err != nil {
		// the parse error contains the address and with it the credentials
		return nil, errors.New("invalid " + profilerAddressKey + " (details hidden, may contain credentials)")
	} else {
		// at debug level the client logs the address including credentials
		l = log.Logger().WithOptions(zap.IncreaseLevel(zap.ErrorLevel)).Sugar()
	}

	p, err := pyroscope.Start(pyroscope.Config{
		ApplicationName: name,
		ProfileTypes:    profileTypes,
		Tags:            tags,
		Logger:          l,
	})
	if err != nil {
		return nil, err
	}

	otel.SetTracerProvider(otelpyroscope.NewTracerProvider(otel.GetTracerProvider()))

	return p, nil
}
