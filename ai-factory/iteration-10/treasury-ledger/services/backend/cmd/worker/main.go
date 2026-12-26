package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.LoadConfig(":18281", 25)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(ctx, cfg, true)
	if err != nil {
		log.Fatalf("bootstrap app: %v", err)
	}
	defer app.Close()

	worker, err := bootstrap.NewWorker(ctx, cfg, app)
	if err != nil {
		log.Fatalf("bootstrap worker: %v", err)
	}
	defer func() {
		if err := worker.Close(); err != nil {
			log.Printf("worker close error: %v", err)
		}
	}()

	log.Printf("treasury-ledger worker started")
	if err := worker.Run(ctx); err != nil && ctx.Err() == nil {
		log.Fatalf("worker exited with error: %v", err)
	}
}
