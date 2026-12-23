package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/library-lending/backend/internal/bootstrap"
	lendinghttp "example.com/library-lending/backend/internal/delivery/http/lending"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	modeFlag := flag.String("mode", "all", "runtime mode: all, api, or worker")
	flag.Parse()
	mode := *modeFlag
	if mode != "all" && mode != "api" && mode != "worker" {
		return fmt.Errorf("unknown mode %q (want all, api, or worker)", mode)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := bootstrap.ParseConfigFromEnv(mode)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("bootstrap application: %w", err)
	}

	runErrCh := make(chan error, 2)
	var httpServer *http.Server
	if mode == "all" || mode == "api" {
		api, serverErr := lendinghttp.NewServer(app.CommandBus(), app.QueryBus(), cfg.APITokens)
		if serverErr != nil {
			app.Close()
			return fmt.Errorf("create http server: %w", serverErr)
		}
		httpServer = &http.Server{
			Addr:              cfg.HTTPAddr,
			Handler:           api,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       15 * time.Second,
			WriteTimeout:      15 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				runErrCh <- fmt.Errorf("http server: %w", err)
			}
		}()
	}
	if mode == "all" || mode == "worker" {
		if err := app.StartWorkers(ctx); err != nil {
			if httpServer != nil {
				_ = httpServer.Close()
			}
			_ = app.Shutdown(context.Background())
			app.Close()
			return fmt.Errorf("start workers: %w", err)
		}
		go func() {
			select {
			case err := <-app.Errors():
				if err != nil {
					runErrCh <- err
				}
			case <-ctx.Done():
			}
		}()
	}

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-runErrCh:
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if httpServer != nil {
		if err := httpServer.Shutdown(shutdownCtx); err != nil && runErr == nil {
			runErr = fmt.Errorf("shutdown http server: %w", err)
		}
	}
	if err := app.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = fmt.Errorf("shutdown workers: %w", err)
	}
	app.Close()
	return runErr
}
