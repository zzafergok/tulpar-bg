// Command api runs the Tulpar HTTP API and internal admin metrics server.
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
		fmt.Fprintf(os.Stderr, "tulpar-api error: %v\n", err)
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

	application, err := app.New(ctx, cfg, false)
	if err != nil {
		return fmt.Errorf("init app: %w", err)
	}
	if err := app.RunHTTP(ctx, application); err != nil {
		return fmt.Errorf("run http server: %w", err)
	}
	return nil
}
