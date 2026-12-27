package service_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/foomo/keel/healthz"
	"github.com/foomo/keel/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type boolProbe bool

func (p boolProbe) Healthz() bool { return bool(p) }

type errorProbe struct{ err error }

func (p errorProbe) Healthz() error { return p.err }

// TestNewHealthz asserts which probe types each endpoint runs and which error it
// reports for a failing boolean probe.
func TestNewHealthz(t *testing.T) {
	t.Parallel()

	types := []healthz.Type{healthz.TypeAlways, healthz.TypeStartup, healthz.TypeLiveness, healthz.TypeReadiness}
	errProbe := errors.New("probe error")

	tests := []struct {
		path string
		runs []healthz.Type
		err  error
	}{
		{"/healthz", []healthz.Type{healthz.TypeAlways, healthz.TypeLiveness, healthz.TypeReadiness}, service.ErrProbeFailed},
		{"/healthz/liveness", []healthz.Type{healthz.TypeAlways, healthz.TypeLiveness}, service.ErrLivenessProbeFailed},
		{"/healthz/readiness", []healthz.Type{healthz.TypeAlways, healthz.TypeReadiness}, service.ErrReadinessProbeFailed},
		{"/healthz/startup", []healthz.Type{healthz.TypeAlways, healthz.TypeStartup}, service.ErrStartupProbeFailed},
	}

	// get serves path with all probes passing except failing, registered as typ,
	// and returns the status code and the logged fields
	get := func(t *testing.T, path string, typ healthz.Type, failing any) (int, string) {
		t.Helper()

		core, logs := observer.New(zap.DebugLevel)

		probes := map[healthz.Type][]any{}
		for _, v := range types {
			probes[v] = []any{boolProbe(true), errorProbe{}}
		}

		if failing != nil {
			probes[typ] = append(probes[typ], failing)
		}

		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
		service.NewHealthz(zap.New(core), "healthz", "localhost:0", "/healthz", probes).Server().Handler.ServeHTTP(rec, req)

		var fields string
		for _, entry := range logs.FilterMessage("healthz probe failed").All() {
			fields += fmt.Sprint(entry.ContextMap())
		}

		return rec.Code, fields
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			t.Parallel()

			code, _ := get(t, tt.path, "", nil)
			require.Equal(t, http.StatusOK, code)

			for _, typ := range types {
				for _, probe := range []struct {
					failing any
					err     error
				}{
					{boolProbe(false), tt.err},
					{errorProbe{errProbe}, errProbe},
					{"unsupported", service.ErrUnhandledHealthzProbe},
				} {
					code, fields := get(t, tt.path, typ, probe.failing)

					if slices.Contains(tt.runs, typ) {
						assert.Equal(t, http.StatusServiceUnavailable, code, "%s: %v", typ, probe.err)
						assert.Contains(t, fields, probe.err.Error())
					} else {
						assert.Equal(t, http.StatusOK, code, "%s: %v", typ, probe.err)
					}
				}
			}
		})
	}
}
