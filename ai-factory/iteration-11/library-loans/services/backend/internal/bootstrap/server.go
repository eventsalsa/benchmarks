package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"

	"github.com/example/library-loans/services/backend/internal/delivery/http/rest"
)

func RunServer(ctx context.Context, cfg Config, logger *slog.Logger) error {
	pool, err := OpenPool(ctx, cfg.DatabaseURL, 20)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := RunMigrations(ctx, pool); err != nil {
		return err
	}

	enc, err := NewEncryption(cfg)
	if err != nil {
		return err
	}

	wmLogger := watermill.NewSlogLogger(logger)
	buses, err := NewBuses(pool, enc, wmLogger)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           rest.NewServer(buses.Command, buses.Query).Handler(cfg.APIToken),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("server listening", slog.String("addr", cfg.HTTPAddr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown server: %w", err)
		}
		logger.Info("server stopped")
		return nil
	case err := <-errCh:
		return err
	}
}
