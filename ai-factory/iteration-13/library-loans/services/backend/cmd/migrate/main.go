package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/config"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.LoadMigrate()
	if err != nil {
		logger.Error("invalid migrate configuration", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	err = bootstrap.RunMigrations(ctx, cfg.DatabaseMigratorURL.Expose())
	cancel()
	if err != nil {
		logger.Error("migration failed", "error", err)
		os.Exit(1)
	}
	logger.Info("all bounded-context migrations applied cleanly")
}
