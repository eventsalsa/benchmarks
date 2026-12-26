package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := bootstrap.LoadConfigFromEnv(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(ctx, cfg)
	if err != nil {
		logger.Error("failed to bootstrap worker", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	logger.Info("starting treasury-ledger worker")
	if err := bootstrap.RunWorker(ctx, app, cfg.NATSURL); err != nil {
		logger.Error("worker exited with error", "error", err)
		os.Exit(1)
	}
	logger.Info("worker stopped")
}
