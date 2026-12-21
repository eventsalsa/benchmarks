package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"clinicqueue/internal/bootstrap"
	deliveryhttp "clinicqueue/internal/delivery/http"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg := bootstrap.DefaultConfig()
	cfg.DatabaseURL = envOr("CLINIC_QUEUE_DATABASE_URL", os.Getenv("DATABASE_URL"))
	if cfg.DatabaseURL == "" {
		return errors.New("CLINIC_QUEUE_DATABASE_URL or DATABASE_URL is required")
	}
	cfg.KEKID = envOr("CLINIC_QUEUE_KEK_ID", cfg.KEKID)
	var err error
	if cfg.KEKKey, err = decodeBase64Env("CLINIC_QUEUE_KEK_KEY_BASE64"); err != nil {
		return err
	}
	if cfg.HMACSecret, err = decodeBase64Env("CLINIC_QUEUE_HMAC_SECRET_BASE64"); err != nil {
		return err
	}
	if raw := os.Getenv("CLINIC_QUEUE_MAX_CONNS"); raw != "" {
		parsed, parseErr := strconv.ParseInt(raw, 10, 32)
		if parseErr != nil || parsed <= 0 {
			return fmt.Errorf("invalid CLINIC_QUEUE_MAX_CONNS: %q", raw)
		}
		cfg.MaxConns = int32(parsed)
	}
	tokens, err := parseAuthTokens(os.Getenv("CLINIC_QUEUE_AUTH_TOKENS"))
	if err != nil {
		return err
	}

	signalCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	runtime, err := bootstrap.NewRuntime(signalCtx, bootstrap.Options{Config: cfg})
	if err != nil {
		return err
	}
	defer runtime.Close()

	startCtx, cancelStart := context.WithTimeout(signalCtx, 30*time.Second)
	defer cancelStart()
	if err := runtime.Start(startCtx); err != nil {
		return err
	}

	handler := deliveryhttp.NewRouter(deliveryhttp.RouterConfig{
		CommandBus: runtime.CommandBus(),
		QueryBus:   runtime.QueryBus(),
		Auth:       deliveryhttp.AuthConfig{Tokens: tokens},
	})
	server := &http.Server{
		Addr:              envOr("CLINIC_QUEUE_ADDR", ":8080"),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case <-signalCtx.Done():
	case err := <-serveErr:
		return err
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return server.Shutdown(shutdownCtx)
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func decodeBase64Env(key string) ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil, fmt.Errorf("%s is required", key)
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", key, err)
	}
	return decoded, nil
}

func parseAuthTokens(raw string) (map[string]deliveryhttp.Identity, error) {
	tokens := make(map[string]deliveryhttp.Identity)
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.SplitN(entry, ":", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid auth token entry %q: want token:actor:role", entry)
		}
		token := strings.TrimSpace(parts[0])
		actor := strings.TrimSpace(parts[1])
		role := strings.TrimSpace(parts[2])
		if token == "" || actor == "" || role == "" {
			return nil, fmt.Errorf("invalid auth token entry %q: empty field", entry)
		}
		tokens[token] = deliveryhttp.Identity{Actor: actor, Role: role}
	}
	return tokens, nil
}
