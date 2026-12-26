package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ThreeDotsLabs/watermill"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := bootstrap.RunMigrations(ctx, cfg.DatabaseURL); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}

	pool, err := bootstrap.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database pool failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	crypto, err := bootstrap.NewCrypto(cfg.MasterKey, cfg.BlindIndexHMACKey)
	if err != nil {
		logger.Error("crypto init failed", "error", err)
		os.Exit(1)
	}

	app, err := bootstrap.NewApp(pool, crypto, bootstrap.AppOptions{})
	if err != nil {
		logger.Error("app wiring failed", "error", err)
		os.Exit(1)
	}

	wmLogger := watermill.NewSlogLogger(logger)
	logger.Info("worker starting")
	if err := bootstrap.RunWorker(ctx, cfg, pool, app, wmLogger); err != nil {
		logger.Error("worker exited with error", "error", err)
		os.Exit(1)
	}
}
