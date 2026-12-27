package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"go.uber.org/fx"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/delivery"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(logger); err != nil {
		logger.Error("api exited with error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.LoadAPIConfig()
	if err != nil {
		return fmt.Errorf("load api config: %w", err)
	}

	var pools bootstrap.APIPools
	var buses bootstrap.BusParams
	app := fx.New(
		fx.NopLogger,
		fx.Supply(cfg),
		bootstrap.APIModule(),
		fx.Populate(&pools, &buses),
	)

	startCtx, cancelStart := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancelStart()
	if err := app.Start(startCtx); err != nil {
		return fmt.Errorf("start api dependencies: %w", err)
	}
	defer func() {
		stopCtx, cancelStop := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancelStop()
		if stopErr := app.Stop(stopCtx); stopErr != nil {
			logger.Error("api dependency shutdown error", "error", stopErr)
		}
	}()

	h := delivery.NewHandler(delivery.Deps{
		PatronsCmd: buses.PatronsCmd,
		PatronsQry: buses.PatronsQry,
		CatalogCmd: buses.CatalogCmd,
		CatalogQry: buses.CatalogQry,
		LoansCmd:   buses.LoansCmd,
		LoansQry:   buses.LoansQry,
		FinesCmd:   buses.FinesCmd,
		FinesQry:   buses.FinesQry,
		AuditQry:   buses.AuditQry,
		ReadyCheck: func(ctx context.Context) error {
			if err := pools.RW.Ping(ctx); err != nil {
				return err
			}
			return pools.RO.Ping(ctx)
		},
	})
	handler, err := delivery.NewServer(h, []byte(cfg.AuthSigningKey.Expose()))
	if err != nil {
		return fmt.Errorf("build http server: %w", err)
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: cfg.ReadTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api server starting", "addr", cfg.HTTPAddr, "db_max_conns", cfg.DBMaxConns)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	select {
	case serveErr := <-errCh:
		return serveErr
	case <-ctx.Done():
		logger.Info("api server shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
