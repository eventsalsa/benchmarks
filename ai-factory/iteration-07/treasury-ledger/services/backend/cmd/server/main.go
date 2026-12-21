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

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/bootstrap"
	deliveryhttp "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/delivery/http"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	opts := bootstrap.Options{
		DSN:               envOrDefault("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/treasury?sslmode=disable"),
		GatewayBaseURL:    envOrDefault("BANK_GATEWAY_URL", "http://localhost:8081"),
		BankWebhookSecret: []byte(envOrDefault("BANK_WEBHOOK_SECRET", "local-bank-webhook-secret")),
		GatewayHTTPClient: &http.Client{Timeout: 10 * time.Second},
		BuildHTTPHandler: func(deps bootstrap.HandlerDeps) http.Handler {
			return deliveryhttp.NewRouter(deliveryhttp.Deps{
				ExpensesCommands:  deps.ExpensesCommands,
				ExpensesQueries:   deps.ExpensesQueries,
				PayoutsCommands:   deps.PayoutsCommands,
				PayoutsQueries:    deps.PayoutsQueries,
				BankWebhookSecret: deps.BankWebhookSecret,
			},
				deliveryhttp.WithHandlerWrapper(deps.WrapHTTPHandler),
				deliveryhttp.WithWebhookHandlerWrapper(deps.WrapWebhookHandler),
			)
		},
	}

	app, err := bootstrap.New(ctx, opts)
	if err != nil {
		log.Fatalf("bootstrap app: %v", err)
	}
	if err := app.Start(ctx); err != nil {
		log.Fatalf("start app: %v", err)
	}
	if err := app.WaitReady(ctx); err != nil {
		log.Fatalf("wait ready: %v", err)
	}

	server := &http.Server{
		Addr:              envOrDefault("HTTP_ADDR", ":8080"),
		Handler:           app.Handler(),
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
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http server shutdown: %v", err)
	}
	if err := app.Close(); err != nil {
		log.Printf("app close: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
