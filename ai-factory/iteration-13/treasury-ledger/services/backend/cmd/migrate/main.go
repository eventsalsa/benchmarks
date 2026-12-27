// Command migrate runs embedded per-BC goose SQL migrations using app_migrator.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("migrations failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	dsn := strings.TrimSpace(os.Getenv("MIGRATOR_DATABASE_URL"))
	if dsn == "" {
		return fmt.Errorf("MIGRATOR_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	logger.Info("applying per-BC goose migrations")
	if err := bootstrap.RunMigrations(ctx, dsn); err != nil {
		return err
	}
	logger.Info("migrations applied successfully")
	return nil
}
