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

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/delivery"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.LoadAPI()
	if err != nil {
		logger.Error("invalid api configuration", "error", err)
		os.Exit(1)
	}

	var cmdBus *command.Bus
	var queryBus *query.Bus
	var readyFn bootstrap.ReadyChecker

	app := fx.New(
		fx.NopLogger,
		fx.Supply(cfg, logger),
		bootstrap.APIModule(),
		fx.Populate(&cmdBus, &queryBus, &readyFn),
	)

	startCtx, cancelStart := context.WithTimeout(context.Background(), 15*time.Second)
	if err := app.Start(startCtx); err != nil {
		cancelStart()
		logger.Error("failed to start api application", "error", err)
		os.Exit(1)
	}
	cancelStart()

	srv := delivery.NewServer(cmdBus, queryBus, delivery.ReadyChecker(readyFn), logger)
	sec := delivery.NewJWTSecurityHandler([]byte(cfg.AuthJWTSecret.Expose()), cfg.AuthJWTIssuer, cfg.AuthJWTAudience)
	handler, err := delivery.NewHTTPHandler(srv, sec, logger)
	if err != nil {
		logger.Error("failed to construct http handler", "error", err)
		os.Exit(1)
	}

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api server listening", "addr", cfg.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down api server")
	case err := <-errCh:
		logger.Error("http server error", "error", err)
	}
	stop()

	shutCtx, cancelShut := context.WithTimeout(context.Background(), cfg.ShutdownPeriod)
	_ = httpSrv.Shutdown(shutCtx)
	stopErr := app.Stop(shutCtx)
	cancelShut()
	if stopErr != nil {
		logger.Error("failed to stop api application cleanly", "error", stopErr)
		os.Exit(1)
	}
}
