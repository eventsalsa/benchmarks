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
	httpdelivery "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/delivery/http"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dsn := envOr("LENDING_DATABASE_URL", envOr("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/library_loans?sslmode=disable"))
	token := envOr("LENDING_AUTH_TOKEN", "dev-token")
	addr := envOr("LENDING_ADDR", ":8080")

	app, err := bootstrap.New(ctx, bootstrap.Config{DSN: dsn})
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		_ = app.Close()
		log.Fatalf("start app: %v", err)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           httpdelivery.NewRouter(app.CommandBus(), app.QueryBus(), httpdelivery.Config{BearerToken: token}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
	if err := app.Close(); err != nil {
		log.Printf("app close: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
