package main

import (
	"context"
	"net/http"
	"time"

	"github.com/foomo/keel"
	"github.com/foomo/keel/service"
	"github.com/spf13/cobra"
	"go.uber.org/zap"
)

func main() {
	cli := keel.NewCLI()

	// main container, default command: `cli` or `cli server`
	cli.AddServer(func(cmd *cobra.Command, _ []string) error {
		svr := keel.NewServer(keel.WithHTTPHealthzService(true))
		svr.AddService(service.NewHTTP(svr.Logger(), "api", "localhost:8080", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("OK"))
		})))
		svr.Run()

		return nil
	})

	// native sidecar: `cli sidecar --addr localhost:8081`
	var sidecarAddr string

	cli.AddSidecar(func(cmd *cobra.Command, _ []string) error {
		// the pod shares one network namespace, so move the probes off the main container port
		service.DefaultHTTPHealthzAddr = ":9401"

		svr := keel.NewServer(keel.WithHTTPHealthzService(true))
		svr.AddService(service.NewHTTP(svr.Logger(), "proxy", sidecarAddr, http.NotFoundHandler()))
		svr.Run()

		return nil
	}).Flags().StringVar(&sidecarAddr, "addr", "localhost:8081", "proxy listen address")

	// init container: `cli init`
	cli.AddInit(func(cmd *cobra.Command, _ []string) error {
		job := keel.NewJob(keel.JobWithName(keel.CLICommandInit), keel.JobWithTimeout(2*time.Minute))
		job.AddStep("wait-for-db", func(ctx context.Context, l *zap.Logger) error {
			l.Info("database reachable")
			return nil
		})
		job.Run()

		return nil
	})

	// helm hook job: `cli migrate`
	cli.Add("migrate", "Run database migrations", func(cmd *cobra.Command, _ []string) error {
		job := keel.NewJob(keel.JobWithName("migrate"))
		job.AddStep("migrate", func(ctx context.Context, l *zap.Logger) error {
			l.Info("running migrations")
			return nil
		})
		job.Run()

		return nil
	})

	// any other command: `cli reindex`
	cli.Add("reindex", "Rebuild the search index", func(cmd *cobra.Command, _ []string) error {
		job := keel.NewJob(keel.JobWithName("reindex"))
		job.AddStep("reindex", func(ctx context.Context, l *zap.Logger) error {
			l.Info("reindexing")
			return nil
		})
		job.Run()

		return nil
	})

	cli.Run()
}
