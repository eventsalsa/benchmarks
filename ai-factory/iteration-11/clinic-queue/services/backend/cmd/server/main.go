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

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := bootstrap.LoadConfigFromEnv()
	if err != nil {
		logger.Error("load config failed", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.Build(ctx, cfg, logger, bootstrap.Options{})
	if err != nil {
		logger.Error("bootstrap failed", "err", err)
		os.Exit(1)
	}
	defer app.Close()

	// Start outbox forwarders and NATS JetStream subscribers.
	go func() {
		if err := app.RunMessaging(ctx); err != nil && ctx.Err() == nil {
			logger.Error("messaging runner exited with error", "err", err)
		}
	}()

	handler := rest.NewServer(app.ReceptionCmd, app.ReceptionQuery, app.ConsultCmd, app.ConsultQuery)
	sec := rest.NewSecurityHandler(rest.StaffTokens{
		Receptionist: cfg.ReceptionistToken,
		Clinician:    cfg.ClinicianToken,
		DPO:          cfg.DPOToken,
	}, app.ReceptionQuery)

	oasServer, err := gen.NewServer(handler, sec, gen.WithErrorHandler(rest.ErrorHandler))
	if err != nil {
		logger.Error("build ogen server failed", "err", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           oasServer,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("starting server", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server shutdown failed", "err", err)
		os.Exit(1)
	}
}
