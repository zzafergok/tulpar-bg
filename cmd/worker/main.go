// Command worker runs the River background job processor.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/tulpar/tulpar-bg/internal/app"
	"github.com/tulpar/tulpar-bg/internal/config"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "tulpar-worker error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	application, err := app.New(ctx, cfg, true)
	if err != nil {
		return fmt.Errorf("init worker app: %w", err)
	}
	if err := app.RunWorker(ctx, application); err != nil {
		return fmt.Errorf("run worker: %w", err)
	}
	return nil
}
