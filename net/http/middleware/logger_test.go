package middleware_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/foomo/keel/keeltest"
	"github.com/foomo/keel/log"
	httplog "github.com/foomo/keel/net/http/log"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func ExampleLogger() {
	svr := keeltest.NewExampleServer()
	defer svr.Close()

	// get logger
	l := svr.Logger()

	// create demo service
	svs := http.NewServeMux()
	svs.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))

		fmt.Println("ok")
	})

	svr.AddService(
		keeltest.NewServiceHTTP(l, "demo", svs,
			middleware.Logger(),
		),
	)

	svr.Start()

	resp, err := http.Get(svr.GetService("demo").URL() + "/") //nolint:noctx
	log.Must(l, err)

	defer resp.Body.Close()

	// Output: ok
}

func ExampleLoggerWithInjectLabeler() {
	svr := keeltest.NewExampleServer()
	defer svr.Close()

	// get logger
	l := svr.Logger()

	// create demo service
	svs := http.NewServeMux()
	svs.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))

		fmt.Println("ok")
	})

	svr.AddService(
		keeltest.NewServiceHTTP(l, "demo", svs,
			func(l *zap.Logger, s string, next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if labeler, ok := httplog.LabelerFromRequest(r); ok {
						labeler.Add(zap.String("injected", "message"))
					}

					next.ServeHTTP(w, r)
				})
			},
			middleware.Logger(
				middleware.LoggerWithInjectLabeler(true),
			),
		),
	)

	svr.Start()

	resp, err := http.Get(svr.GetService("demo").URL() + "/") //nolint:noctx
	log.Must(l, err)

	defer resp.Body.Close()

	// Output: ok
}

func ExampleLoggerWithLevel() {
	svr := keeltest.NewExampleServer()
	defer svr.Close()

	// get logger
	l := svr.Logger()

	// create demo service
	svs := http.NewServeMux()
	svs.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))

		fmt.Println("ok")
	})

	svr.AddService(
		keeltest.NewServiceHTTP(l, "demo", svs,
			// log successful requests at debug, slow ones still at info
			middleware.Logger(
				middleware.LoggerWithLevel(zapcore.DebugLevel),
				middleware.LoggerWithMinInfoDuration(time.Second),
			),
		),
	)

	svr.Start()

	resp, err := http.Get(svr.GetService("demo").URL() + "/") //nolint:noctx
	log.Must(l, err)

	defer resp.Body.Close()

	// Output: ok
}

func TestLogger_Level(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		opts     []middleware.LoggerOption
		status   int
		sleep    time.Duration
		cancel   bool
		wantLogs int
		want     zapcore.Level
	}{
		{name: "default 200 info", status: http.StatusOK, wantLogs: 1, want: zapcore.InfoLevel},
		{name: "default 404 warn", status: http.StatusNotFound, wantLogs: 1, want: zapcore.WarnLevel},
		{name: "default 500 error", status: http.StatusInternalServerError, wantLogs: 1, want: zapcore.ErrorLevel},
		{
			name:   "debug 200 fast dropped",
			opts:   []middleware.LoggerOption{middleware.LoggerWithLevel(zapcore.DebugLevel)},
			status: http.StatusOK,
		},
		{
			name:     "debug 404 warn",
			opts:     []middleware.LoggerOption{middleware.LoggerWithLevel(zapcore.DebugLevel)},
			status:   http.StatusNotFound,
			wantLogs: 1,
			want:     zapcore.WarnLevel,
		},
		{
			name:     "debug 503 error",
			opts:     []middleware.LoggerOption{middleware.LoggerWithLevel(zapcore.DebugLevel)},
			status:   http.StatusServiceUnavailable,
			wantLogs: 1,
			want:     zapcore.ErrorLevel,
		},
		{
			name: "debug 200 slow info",
			opts: []middleware.LoggerOption{
				middleware.LoggerWithLevel(zapcore.DebugLevel),
				middleware.LoggerWithMinInfoDuration(10 * time.Millisecond),
			},
			status:   http.StatusOK,
			sleep:    20 * time.Millisecond,
			wantLogs: 1,
			want:     zapcore.InfoLevel,
		},
		{
			name: "debug 200 below min info duration dropped",
			opts: []middleware.LoggerOption{
				middleware.LoggerWithLevel(zapcore.DebugLevel),
				middleware.LoggerWithMinInfoDuration(time.Minute),
			},
			status: http.StatusOK,
		},
		{
			name:     "debug 200 canceled info",
			opts:     []middleware.LoggerOption{middleware.LoggerWithLevel(zapcore.DebugLevel)},
			status:   http.StatusOK,
			cancel:   true,
			wantLogs: 1,
			want:     zapcore.InfoLevel,
		},
		{
			name:     "warn level 200 stays warn",
			opts:     []middleware.LoggerOption{middleware.LoggerWithLevel(zapcore.WarnLevel)},
			status:   http.StatusOK,
			cancel:   true,
			wantLogs: 1,
			want:     zapcore.WarnLevel,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			core, logs := observer.New(zapcore.InfoLevel)

			handler := middleware.Logger(tt.opts...)(zap.New(core), "test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(tt.sleep)
				w.WriteHeader(tt.status)
			}))

			ctx, cancel := context.WithCancel(t.Context())
			if tt.cancel {
				cancel()
			} else {
				defer cancel()
			}

			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

			entries := logs.All()
			require.Len(t, entries, tt.wantLogs)

			if tt.wantLogs > 0 {
				assert.Equal(t, tt.want, entries[0].Level)
				assert.Equal(t, "handled http request", entries[0].Message)
				assert.Equal(t, int64(tt.status), entries[0].ContextMap()["http_response_status_code"])
			}
		})
	}
}

func TestLogger_DebugEnabled(t *testing.T) {
	t.Parallel()

	core, logs := observer.New(zapcore.DebugLevel)

	handler := middleware.Logger(middleware.LoggerWithLevel(zapcore.DebugLevel))(zap.New(core), "test", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))

	entries := logs.All()
	require.Len(t, entries, 1)
	assert.Equal(t, zapcore.DebugLevel, entries[0].Level)
}
