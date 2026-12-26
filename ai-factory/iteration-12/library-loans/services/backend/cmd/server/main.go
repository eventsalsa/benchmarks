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

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/delivery"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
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

	handler := delivery.NewHandler(app.CommandBus, app.QueryBus)
	sec := delivery.NewSecurityHandler(cfg.APIAuthToken, cfg.ManagerAuthToken)
	oasServer, err := oas.NewServer(handler, sec, oas.WithErrorHandler(delivery.ErrorHandler))
	if err != nil {
		logger.Error("oas server init failed", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           oasServer,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	logger.Info("server listening", "addr", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
