package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/delivery"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	writeTimeout      = 15 * time.Second
	idleTimeout       = 60 * time.Second
)

func main() {
	app := fx.New(
		bootstrap.Module(),
		fx.NopLogger,
		fx.Provide(newHTTPMux),
		fx.Invoke(registerHTTPServer),
	)
	app.Run()
}

func newHTTPMux(cmdBus *command.Bus, queryBus *query.Bus, verifier *auth.Verifier, ready *bootstrap.Readiness) (*http.ServeMux, error) {
	return delivery.NewMux(cmdBus, queryBus, verifier, ready.IsReady)
}

func registerHTTPServer(lc fx.Lifecycle, shutdowner fx.Shutdowner, cfg config.ServerConfig, logger *slog.Logger, mux *http.ServeMux) {
	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           mux,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			logger.Info("starting HTTP server", "config", cfg)
			go func() {
				if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logger.Error("HTTP server failed", "error", err)
					if sdErr := shutdowner.Shutdown(fx.ExitCode(1)); sdErr != nil {
						logger.Error("graceful shutdown failed", "error", sdErr)
						os.Exit(1)
					}
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			logger.Info("stopping HTTP server", "addr", cfg.HTTPAddr)
			if err := srv.Shutdown(ctx); err != nil {
				return fmt.Errorf("shutdown HTTP server: %w", err)
			}
			return nil
		},
	})
}
