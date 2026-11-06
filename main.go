// Command jobparser scans job sources, rates new jobs and serves the job table.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"JobParser/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	if err != nil {
		slog.Error("jobparser failed", "err", err)
		os.Exit(1)
	}
}
