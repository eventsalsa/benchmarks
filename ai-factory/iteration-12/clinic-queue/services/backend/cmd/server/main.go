// Command server runs the unified clinic-queue HTTP API, consumer daemon, and NATS JetStream subscribers.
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

	"golang.org/x/sync/errgroup"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	httpapi "github.com/example/clinic-queue/services/backend/internal/delivery/http"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := bootstrap.LoadConfigFromEnv()
	if err != nil {
		logger.Error("invalid configuration", "error", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.Build(ctx, cfg, logger, nil)
	if err != nil {
		logger.Error("failed to build application", "error", err.Error())
		os.Exit(1)
	}
	defer app.Close()

	oasServer, err := httpapi.NewServer(app.CommandBus, app.QueryBus, httpapi.AuthTokens{
		ReceptionistToken: cfg.ReceptionistToken,
		ClinicianToken:    cfg.ClinicianToken,
		KioskToken:        cfg.KioskToken,
	}, logger)
	if err != nil {
		logger.Error("failed to build http server", "error", err.Error())
		os.Exit(1)
	}

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           oasServer,
		ReadHeaderTimeout: 10 * time.Second,
	}

	g, gCtx := errgroup.WithContext(ctx)

	g.Go(func() error {
		logger.Info("starting reception consumer daemon")
		if err := app.ReceptionDaemon.Start(gCtx); err != nil {
			return err
		}
		<-gCtx.Done()
		app.ReceptionDaemon.Stop()
		return nil
	})

	g.Go(func() error {
		logger.Info("starting consultations NATS JetStream inbound ACL")
		return app.InboundACL.Run(gCtx)
	})

	g.Go(func() error {
		logger.Info("starting HTTP server", "addr", cfg.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	})

	g.Go(func() error {
		<-gCtx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutCtx)
	})

	if err := g.Wait(); err != nil {
		logger.Error("server exited with error", "error", err.Error())
		os.Exit(1)
	}
	logger.Info("server shutdown complete")
}
