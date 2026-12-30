<p align="center">
  <img alt="keel" src="docs/public/keel.png" width="240" height="240"/>
</p>

<h1 align="center">keel</h1>

<p align="center">Opinionated way to run Go services on Kubernetes</p>

<p align="center">
  <a href="https://github.com/foomo/keel/releases"><img alt="Release" src="https://img.shields.io/github/v/release/foomo/keel?style=flat-square"></a>
  <a href="https://github.com/foomo/keel/actions/workflows/test.yml"><img alt="Tests" src="https://img.shields.io/github/actions/workflow/status/foomo/keel/test.yml?branch=main&style=flat-square&label=tests"></a>
  <a href="https://app.codecov.io/gh/foomo/keel"><img alt="Coverage" src="https://img.shields.io/codecov/c/github/foomo/keel?style=flat-square"></a>
  <a href="https://pkg.go.dev/github.com/foomo/keel"><img alt="Go Reference" src="https://img.shields.io/badge/go-reference-007d9c?style=flat-square"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/foomo/keel?style=flat-square"></a>
</p>

keel handles what every service in a cluster needs, so that `main.go` only wires up your code:

- **Graceful shutdown:** readiness fails first, then services and connections close in order within a shared time budget.
- **Health probes:** startup, readiness and liveness endpoints for the kubelet.
- **Observability:** OpenTelemetry traces, metrics and logs, configured by environment variables, plus structured logging with zap.
- **Configuration:** typed getters on top of viper, with environment variables and remote sources.
- **HTTP:** middlewares for servers and round trippers for clients, such as authentication, CORS, retries and circuit breaking.
- **Jobs and CLI:** one image as main container, init container, sidecar or Helm hook.

## Install

```bash
go get github.com/foomo/keel
```

## Quick start

```go
package main

import (
	"net/http"

	"github.com/foomo/keel"
	"github.com/foomo/keel/net/http/middleware"
	"github.com/foomo/keel/service"
)

func main() {
	svr := keel.NewServer(
		keel.WithTelemetry(),              // configured by OTEL_* variables
		keel.WithHTTPHealthzService(true), // :9400/healthz
	)

	l := svr.Logger()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("OK"))
	})

	svr.AddService(
		service.NewHTTP(l, "api", ":8080", mux,
			middleware.Telemetry(),
			middleware.Logger(),
			middleware.Recover(),
		),
	)

	svr.Run() // blocks until SIGINT or SIGTERM, then shuts down gracefully
}
```

```bash
curl localhost:8080                   # OK
curl localhost:9400/healthz/readiness
```

## Jobs

A `Job` runs steps to completion instead of waiting for a signal, for example in a Kubernetes `Job` or init container:

```go
job := keel.NewJob(keel.JobWithName("migrate"))
job.AddStep("migrate", func(ctx context.Context, l *zap.Logger) error {
	return migrate(ctx)
})
job.Run()
```

To ship servers and jobs in one binary, see the [cli example](examples/cli).

## Built-in services

Enable a service with its option, or override that default with its config key. For example, `SERVICE_PPROF_ENABLED=true` enables pprof if the option is present.

| Option | Config key | Default address |
|---|---|---|
| `WithHTTPHealthzService` | `service.healthz.enabled` | `:9400/healthz` |
| `WithHTTPPrometheusService` | `service.prometheus.enabled` | `:9200/metrics` |
| `WithHTTPZapService` | `service.zap.enabled` | `localhost:9100/log` |
| `WithHTTPViperService` | `service.viper.enabled` | `localhost:9300/config` |
| `WithHTTPPProfService` | `service.pprof.enabled` | `localhost:6060/debug/pprof` |

## Environment variables

| Variable | Default | Description |
|---|---|---|
| `LOG_LEVEL` | `info` | Minimum log level |
| `LOG_FORMAT` | `json` | `json` or `console` |
| `KEEL_GRACEFUL_PERIOD` | `30` | Shutdown budget in seconds; match it with `terminationGracePeriodSeconds` |
| `OTEL_SERVICE_NAME` | | Service name in telemetry |
| `OTEL_TRACES_EXPORTER` | `none` | `none`, `console` or `otlp` |
| `OTEL_METRICS_EXPORTER` | `none` | `none`, `console`, `otlp` or `prometheus` |
| `OTEL_LOGS_EXPORTER` | `none` | `none`, `console` or `otlp` |

The exporter variables require `WithTelemetry`. The [telemetry package](https://pkg.go.dev/github.com/foomo/keel/telemetry) documents all `OTEL_*` variables.

## Integrations

Client libraries live in their own modules, so you only pull in what you use:

| Module | Provides |
|---|---|
| [`github.com/foomo/keel/integration/gotsrpc`](https://pkg.go.dev/github.com/foomo/keel/integration/gotsrpc) | GoTSRPC clients and proxies as services |
| [`github.com/foomo/keel/integration/nats`](https://pkg.go.dev/github.com/foomo/keel/integration/nats) | NATS and JetStream connections, drained on shutdown |
| [`github.com/foomo/keel/integration/temporal`](https://pkg.go.dev/github.com/foomo/keel/integration/temporal) | Temporal clients and workers |
| [`github.com/foomo/keel/net/stream`](https://pkg.go.dev/github.com/foomo/keel/net/stream) | Typed JetStream publishers and subscribers |
| [`github.com/foomo/keel/persistence/mongo`](https://pkg.go.dev/github.com/foomo/keel/persistence/mongo) | MongoDB persistor, optimistic locking and distributed locks |
| [`github.com/foomo/keel/persistence/postgres`](https://pkg.go.dev/github.com/foomo/keel/persistence/postgres) | PostgreSQL persistor |

## Documentation

- [Package documentation](https://pkg.go.dev/github.com/foomo/keel), including examples for single functions such as middlewares
- [Example programs](examples): [cli](examples/cli), [graceful](examples/graceful), [healthz](examples/healthz), [persistence](examples/persistence), [remoteconfig](examples/remoteconfig), [services](examples/services), [stream](examples/stream), [telemetry](examples/telemetry)

## How to Contribute

Contributions are welcome! Please read the [contributing guide](docs/CONTRIBUTING.md).

![Contributors](https://contributors-table.vercel.app/image?repo=foomo/keel&width=50&columns=15)

## License

Distributed under MIT License, please read the [license file](LICENSE) for more details.

_Made with ♥ [foomo](https://www.foomo.org) by [bestbytes](https://www.bestbytes.com)_
