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

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/delivery/http/rest"
)

const (
	defaultHTTPAddr        = ":8080"
	defaultBankPayoutURL   = "http://localhost:8081"
	shutdownGracePeriod    = 10 * time.Second
	serverReadHeaderPeriod = 5 * time.Second
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	httpAddr := envOrDefault("HTTP_ADDR", defaultHTTPAddr)
	bankURL := envOrDefault("BANK_PAYOUT_GATEWAY_URL", defaultBankPayoutURL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.New(ctx, bootstrap.Config{
		DatabaseURL:       databaseURL,
		BankPayoutBaseURL: bankURL,
	})
	if err != nil {
		log.Fatalf("bootstrap application: %v", err)
	}
	defer app.Stop()

	server := &http.Server{
		Addr:              httpAddr,
		Handler:           rest.NewRouter(app.Commands(), app.Queries()),
		ReadHeaderTimeout: serverReadHeaderPeriod,
	}
	go func() {
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			log.Printf("http server error: %v", serveErr)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGracePeriod)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http server shutdown: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
