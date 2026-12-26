package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"

	"github.com/ThreeDotsLabs/watermill"

	"library-loans/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.LoadConfig(10)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := bootstrap.NewPool(ctx, cfg.DatabaseURL, cfg.MaxConns)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	crypto, err := bootstrap.NewCrypto(cfg.KEKID, cfg.KEKKey, cfg.EmailHMACSecret)
	if err != nil {
		log.Fatalf("init crypto: %v", err)
	}

	logger := watermill.NewStdLogger(false, false)
	app, err := bootstrap.BuildLendingApp(pool, crypto, logger)
	if err != nil {
		log.Fatalf("build app: %v", err)
	}

	worker, err := bootstrap.BuildWorker(pool, app, cfg.NATSURL, logger)
	if err != nil {
		log.Fatalf("build worker: %v", err)
	}

	log.Printf("lending worker running (nats=%s)", cfg.NATSURL)
	if err := worker.Run(ctx); err != nil {
		log.Fatalf("worker error: %v", err)
	}
}
