package service

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/foomo/keel/healthz"
	"github.com/foomo/keel/interfaces"
	"github.com/foomo/keel/log"
	semconv "go.opentelemetry.io/otel/semconv/v1.43.0"
	"go.uber.org/zap"
)

// Default name, address and path of the health probe service registered by
// keel.WithHTTPHealthzService.
var (
	DefaultHTTPHealthzName = "healthz"
	DefaultHTTPHealthzAddr = ":9400"
	DefaultHTTPHealthzPath = "/healthz"
)

// Errors reported by the health probe handlers.
var (
	// ErrUnhandledHealthzProbe is reported for a probe of an unsupported type.
	ErrUnhandledHealthzProbe = errors.New("unhandled healthz probe")
	// ErrProbeFailed is reported when a boolean probe fails on the aggregate path.
	ErrProbeFailed = errors.New("probe failed")
	// ErrLivenessProbeFailed is reported when a boolean liveness probe fails.
	ErrLivenessProbeFailed = errors.New("liveness probe failed")
	// ErrReadinessProbeFailed is reported when a boolean readiness probe fails.
	ErrReadinessProbeFailed = errors.New("readiness probe failed")
	// ErrStartupProbeFailed is reported when a boolean startup probe fails.
	ErrStartupProbeFailed = errors.New("startup probe failed")
)

// NewHealthz returns an [HTTP] service serving health checks for probes:
//
//   - path runs all probes except [healthz.TypeStartup] ones
//   - path/liveness runs [healthz.TypeAlways] and [healthz.TypeLiveness] probes
//   - path/readiness runs [healthz.TypeAlways] and [healthz.TypeReadiness] probes
//   - path/startup runs [healthz.TypeAlways] and [healthz.TypeStartup] probes
//
// Each endpoint responds 200 OK when all probes pass and 503 Service
// Unavailable at the first failing probe, whose error is only logged at debug
// level. probes is read on every request without synchronization, so it must
// not be modified once the service has been started, which for init services
// happens in keel.NewServer, before Run. Use [NewHealthzFunc] to add probes
// later.
func NewHealthz(l *zap.Logger, name, addr, path string, probes map[healthz.Type][]any) *HTTP {
	return NewHealthzFunc(l, name, addr, path, func() map[healthz.Type][]any { return probes })
}

// NewHealthzFunc is like [NewHealthz] but calls probes on every request to get
// the probes to run. probes must be safe for concurrent use and the returned map
// must not be modified afterwards.
func NewHealthzFunc(l *zap.Logger, name, addr, path string, probes func() map[healthz.Type][]any) *HTTP {
	handler := http.NewServeMux()

	call := func(ctx context.Context, probe any) (bool, error) {
		switch h := probe.(type) {
		case healthz.BoolHealthzer:
			return h.Healthz(), nil
		case healthz.BoolHealthzerWithContext:
			return h.Healthz(ctx), nil
		case healthz.ErrorHealthzer:
			return true, h.Healthz()
		case healthz.ErrorHealthzWithContext:
			return true, h.Healthz(ctx)
		case interfaces.ErrorPinger:
			return true, h.Ping()
		case interfaces.ErrorPingerWithContext:
			return true, h.Ping(ctx)
		default:
			return false, ErrUnhandledHealthzProbe
		}
	}

	// serve runs ps and reports failed for a failing boolean probe
	serve := func(w http.ResponseWriter, r *http.Request, ps []any, failed error) {
		for _, p := range ps {
			ok, err := call(r.Context(), p)
			if err == nil && !ok {
				err = failed
			}

			if err != nil {
				log.WithError(l, err).With(log.Attribute(semconv.URLFull(r.RequestURI))).Debug("healthz probe failed")
				http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)

				return
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("OK"))
	}

	handler.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		var ps []any

		for typ, values := range probes() {
			if typ != healthz.TypeStartup {
				ps = append(ps, values...)
			}
		}

		serve(w, r, ps, ErrProbeFailed)
	})

	for typ, failed := range map[healthz.Type]error{
		healthz.TypeLiveness:  ErrLivenessProbeFailed,
		healthz.TypeReadiness: ErrReadinessProbeFailed,
		healthz.TypeStartup:   ErrStartupProbeFailed,
	} {
		handler.HandleFunc(path+"/"+typ.String(), func(w http.ResponseWriter, r *http.Request) {
			all := probes()
			serve(w, r, slices.Concat(all[healthz.TypeAlways], all[typ]), failed)
		})
	}

	return NewHTTP(l, name, addr, handler)
}

// NewDefaultHTTPProbes returns [NewHealthz] using [DefaultHTTPHealthzName],
// [DefaultHTTPHealthzAddr] and [DefaultHTTPHealthzPath].
//
// Deprecated: Use [NewHealthzFunc], or keel.WithHTTPHealthzService for a server.
func NewDefaultHTTPProbes(l *zap.Logger, probes map[healthz.Type][]any) *HTTP {
	return NewHealthz(
		l,
		DefaultHTTPHealthzName,
		DefaultHTTPHealthzAddr,
		DefaultHTTPHealthzPath,
		probes,
	)
}
