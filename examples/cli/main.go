package main

import (
	"context"
	"net/http"
	"time"

	"github.com/foomo/keel"
	"github.com/foomo/keel/service"
	"go.uber.org/zap"
)

func main() {
	cli := keel.NewCLI()

	// main container, default command: `cli` or `cli server`
	cli.AddServer(func() {
		svr := keel.NewServer(keel.WithHTTPHealthzService(true))
		svr.AddService(service.NewHTTP(svr.Logger(), "api", "localhost:8080", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("OK"))
		})))
		svr.Run()
	})

	// native sidecar: `cli sidecar`
	cli.AddSidecar(func() {
		// the pod shares one network namespace, so move the probes off the main container port
		service.DefaultHTTPHealthzAddr = ":9401"

		svr := keel.NewServer(keel.WithHTTPHealthzService(true))
		svr.AddService(service.NewHTTP(svr.Logger(), "proxy", "localhost:8081", http.NotFoundHandler()))
		svr.Run()
	})

	// init container: `cli init-container`
	cli.AddInitContainer(func() {
		job := keel.NewJob(keel.JobWithName(keel.CLICommandInitContainer), keel.JobWithTimeout(2*time.Minute))
		job.AddStep("wait-for-db", func(ctx context.Context, l *zap.Logger) error {
			l.Info("database reachable")
			return nil
		})
		job.Run()
	})

	// helm hook: `cli pre-upgrade`
	cli.AddHelmHook(keel.HelmHookPreUpgrade, func() {
		job := keel.NewJob(keel.JobWithName(string(keel.HelmHookPreUpgrade)))
		job.AddStep("migrate", func(ctx context.Context, l *zap.Logger) error {
			l.Info("running migrations")
			return nil
		})
		job.Run()
	})

	// any other command: `cli reindex`
	cli.Add("reindex", "rebuild the search index", func() {
		job := keel.NewJob(keel.JobWithName("reindex"))
		job.AddStep("reindex", func(ctx context.Context, l *zap.Logger) error {
			l.Info("reindexing")
			return nil
		})
		job.Run()
	})

	cli.Run()
}
