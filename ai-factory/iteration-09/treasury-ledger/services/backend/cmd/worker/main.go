package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"example.com/treasury-ledger/internal/bootstrap"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := bootstrap.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	app, err := bootstrap.New(ctx, cfg, bootstrap.Hooks{})
	if err != nil {
		log.Fatalf("build app: %v", err)
	}
	defer app.Close()

	if err := app.RunWorker(ctx); err != nil {
		log.Fatalf("run worker: %v", err)
	}
}
