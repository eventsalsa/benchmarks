package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := bootstrap.LoadConfigFromEnv(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(ctx, cfg)
	if err != nil {
		logger.Error("failed to bootstrap server", "error", err)
		os.Exit(1)
	}
	defer app.Close()

	srv, err := rest.NewHTTPServer(cfg.HTTPAddr, app.CommandBus, app.QueryBus, cfg.APIBearerToken, cfg.WebhookHMACSecret)
	if err != nil {
		logger.Error("failed to build HTTP server", "error", err)
		os.Exit(1)
	}

	go func() {
		logger.Info("starting treasury-ledger server", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped")
}
