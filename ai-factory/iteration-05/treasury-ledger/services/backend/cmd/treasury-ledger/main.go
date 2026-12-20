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

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/bootstrap"
	rest "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/delivery/http/rest"
)

const (
	defaultHTTPAddr         = ":8080"
	defaultBankPayoutURL    = "http://localhost:8081"
	serverReadHeaderTimeout = 5 * time.Second
	shutdownTimeout         = 10 * time.Second
)

func main() {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	bankPayoutURL := os.Getenv("BANK_PAYOUT_BASE_URL")
	if bankPayoutURL == "" {
		bankPayoutURL = defaultBankPayoutURL
	}
	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.New(ctx, bootstrap.Options{
		DSN:               dsn,
		BankPayoutBaseURL: bankPayoutURL,
		PoolMaxConns:      16,
		Clock:             time.Now,
	})
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		log.Fatalf("start: %v", err)
	}

	server := rest.NewServer(app.CommandBus, app.QueryBus)
	httpServer := &http.Server{
		Addr:              httpAddr,
		Handler:           server,
		ReadHeaderTimeout: serverReadHeaderTimeout,
	}
	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		log.Printf("http server: %v", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	if err := app.Stop(shutdownCtx); err != nil {
		log.Printf("stop app: %v", err)
	}
}
