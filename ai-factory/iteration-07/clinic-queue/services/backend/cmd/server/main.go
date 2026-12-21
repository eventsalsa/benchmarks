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

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/bootstrap"
)

func main() {
	cfg, err := bootstrap.ConfigFromEnv()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := bootstrap.OpenPool(ctx, cfg)
	if err != nil {
		log.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	if err := bootstrap.ApplyMigrations(ctx, pool); err != nil {
		log.Fatalf("migrations: %v", err)
	}
	app, err := bootstrap.New(ctx, pool, cfg)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	defer app.Stop()

	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{
		Addr:              address,
		Handler:           app.Handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Printf("http server error: %v", serveErr)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	app.Stop()
}
