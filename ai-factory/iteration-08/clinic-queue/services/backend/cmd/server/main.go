// Command server runs the unified clinic-queue HTTP API, Watermill router, and consumer daemon.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"clinic-queue/backend/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	if err := app.Run(ctx); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
