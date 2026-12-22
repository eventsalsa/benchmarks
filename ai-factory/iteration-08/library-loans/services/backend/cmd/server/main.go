package main

import (
	"context"
	"errors"
	"log"
	stdhttp "net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/watermill"

	"example.com/library-loans/services/backend/internal/bootstrap"
	deliveryhttp "example.com/library-loans/services/backend/internal/delivery/http"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("server: %v", err)
	}
}

func run() error {
	cfg, err := bootstrap.LoadConfigFromEnv()
	if err != nil {
		return err
	}
	app, err := bootstrap.NewApp(context.Background(), cfg, bootstrap.Options{
		Logger: watermill.NewStdLogger(false, false),
	})
	if err != nil {
		return err
	}
	if err := app.Start(context.Background()); err != nil {
		_ = app.Close()
		return err
	}
	tokens := make(map[string]deliveryhttp.TokenPrincipal, len(cfg.AuthTokens))
	for token, principal := range cfg.AuthTokens {
		tokens[token] = deliveryhttp.TokenPrincipal{
			Role:      principal.Role,
			SubjectID: principal.SubjectID,
		}
	}
	handler, err := deliveryhttp.NewServer(app.CommandBus, app.QueryBus, tokens, nil)
	if err != nil {
		_ = app.Close()
		return err
	}
	httpServer := &stdhttp.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("lending server listening on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, stdhttp.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var runErr error
	select {
	case <-ctx.Done():
	case runErr = <-serverErr:
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && runErr == nil {
		runErr = err
	}
	if err := app.Close(); err != nil && runErr == nil {
		runErr = err
	}
	return runErr
}
