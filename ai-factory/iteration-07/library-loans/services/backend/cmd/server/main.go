package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/bootstrap"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func run() error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	secret := os.Getenv("AUTH_HMAC_SECRET")
	if secret == "" {
		log.Fatal("AUTH_HMAC_SECRET is required")
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.New(ctx, bootstrap.Config{
		DatabaseURL: databaseURL,
		HMACSecret:  []byte(secret),
	})
	if err != nil {
		return err
	}
	if err := bootstrap.Migrate(ctx, app.Pool); err != nil {
		app.Pool.Close()
		return err
	}

	routerErrCh := make(chan error, 1)
	go func() {
		routerErrCh <- app.Router.Run(ctx)
	}()
	select {
	case <-app.Router.Running():
	case err := <-routerErrCh:
		_ = app.Close()
		return err
	case <-ctx.Done():
		_ = app.Close()
		return nil
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           app.Handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErrCh := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
			return
		}
		serverErrCh <- nil
	}()

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-serverErrCh:
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && serveErr == nil {
		serveErr = err
	}
	if err := app.Router.Close(); err != nil && serveErr == nil {
		serveErr = err
	}
	if routerErr := <-routerErrCh; routerErr != nil && serveErr == nil {
		serveErr = routerErr
	}
	app.Pool.Close()
	return serveErr
}
