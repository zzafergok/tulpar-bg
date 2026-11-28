package app

import (
	"context"
	"fmt"
	"time"
)

// RunWorker starts the River background job processor and shuts it down cleanly on ctx cancellation.
func RunWorker(ctx context.Context, application *App) error {
	if err := application.River.Start(ctx); err != nil {
		return fmt.Errorf("start river worker: %w", err)
	}
	application.Logger.InfoContext(ctx, "river worker started")

	<-ctx.Done()
	application.Logger.InfoContext(ctx, "stopping river worker")

	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	defer cancel()

	if err := application.River.Stop(stopCtx); err != nil {
		return fmt.Errorf("stop river worker: %w", err)
	}
	return application.Close(stopCtx)
}
