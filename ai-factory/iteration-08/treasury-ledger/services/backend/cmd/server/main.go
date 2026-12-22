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

	"treasury-ledger/backend/internal/bootstrap"
	deliveryhttp "treasury-ledger/backend/internal/delivery/http"
)

const serverShutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := bootstrap.LoadConfig()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.NewApp(ctx, cfg)
	if err != nil {
		return err
	}
	defer app.Close()

	tokens := make(map[string]deliveryhttp.Principal, len(cfg.Tokens))
	for token, entry := range cfg.Tokens {
		tokens[token] = deliveryhttp.Principal{
			ID:   entry.ID,
			Role: deliveryhttp.Role(entry.Role),
		}
	}

	handler := deliveryhttp.NewHandler(app.CommandBus, app.QueryBus)
	authenticator := deliveryhttp.NewBearerAuthenticator(tokens)
	httpHandler, err := deliveryhttp.NewServer(handler, authenticator, cfg.BankWebhookSecret)
	if err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpHandler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), serverShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return nil
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
