package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/eventsalsa/clinic-queue/services/backend/internal/bootstrap"
	deliveryhttp "github.com/eventsalsa/clinic-queue/services/backend/internal/delivery/http"
)

const (
	defaultHTTPAddr = ":8080"
	defaultKEKID    = "clinic-kek-v1"
	localKEKSize    = 32
	shutdownTimeout = 10 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx); err != nil {
		log.Fatalf("clinic-queue: %v", err)
	}
}

func run(ctx context.Context) error {
	cfg, httpAddr, err := loadConfig()
	if err != nil {
		return err
	}

	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		return err
	}
	if err := app.Start(ctx); err != nil {
		_ = app.Close()
		return err
	}

	handler := deliveryhttp.NewServer(app.CommandBus, app.QueryBus)
	server := &http.Server{
		Addr:              httpAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()
	log.Printf("clinic-queue listening on %s", httpAddr)

	var serveFailure error
	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveFailure = err
		}
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutdownErr := server.Shutdown(shutdownCtx)
	closeErr := app.Close()

	if serveFailure != nil {
		return fmt.Errorf("serve HTTP: %w", serveFailure)
	}
	if shutdownErr != nil {
		return fmt.Errorf("shutdown HTTP server: %w", shutdownErr)
	}
	return closeErr
}

func loadConfig() (bootstrap.Config, string, error) {
	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return bootstrap.Config{}, "", errors.New("DATABASE_URL is required")
	}

	httpAddr := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if httpAddr == "" {
		httpAddr = defaultHTTPAddr
	}

	kekID := strings.TrimSpace(os.Getenv("CLINIC_KEK_ID"))
	if kekID == "" {
		kekID = defaultKEKID
	}

	kekBase64 := strings.TrimSpace(os.Getenv("CLINIC_LOCAL_KEK_BASE64"))
	var localKEK []byte
	if kekBase64 == "" {
		localKEK = make([]byte, localKEKSize)
		if _, err := rand.Read(localKEK); err != nil {
			return bootstrap.Config{}, "", fmt.Errorf("generate ephemeral local KEK: %w", err)
		}
		log.Printf("CLINIC_LOCAL_KEK_BASE64 not set; using an ephemeral local KEK for development")
	} else {
		decoded, err := base64.StdEncoding.DecodeString(kekBase64)
		if err != nil {
			return bootstrap.Config{}, "", fmt.Errorf("decode CLINIC_LOCAL_KEK_BASE64: %w", err)
		}
		if len(decoded) != localKEKSize {
			return bootstrap.Config{}, "", fmt.Errorf("CLINIC_LOCAL_KEK_BASE64 must decode to %d bytes, got %d", localKEKSize, len(decoded))
		}
		localKEK = decoded
	}

	return bootstrap.Config{
		DatabaseURL: databaseURL,
		LocalKEK:    localKEK,
		KEKID:       kekID,
	}, httpAddr, nil
}
