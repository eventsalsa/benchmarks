package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"clinicqueue.dev/backend/internal/bootstrap"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	apiOnly := flag.Bool("api-only", false, "run the HTTP API without background workers")
	workerOnly := flag.Bool("worker-only", false, "run background workers without the HTTP API")
	listPoison := flag.Bool("list-poison", false, "list durably retained poison messages as JSON and exit")
	replayPoison := flag.Bool("replay-poison", false, "replay pending poison messages to their original contract topics and exit")
	poisonID := flag.String("poison-id", "", "optional poison message id for -replay-poison")
	poisonLimit := flag.Int("poison-limit", 100, "maximum poison messages to list")
	flag.Parse()

	if *listPoison && *replayPoison {
		return fmt.Errorf("-list-poison and -replay-poison are mutually exclusive")
	}
	if (*listPoison || *replayPoison) && (*apiOnly || *workerOnly) {
		return fmt.Errorf("poison maintenance modes cannot be combined with -api-only or -worker-only")
	}
	if *poisonID != "" && !*replayPoison {
		return fmt.Errorf("-poison-id requires -replay-poison")
	}

	cfg, err := bootstrap.LoadConfigFromEnv()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app, err := bootstrap.New(ctx, cfg)
	if err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	defer app.Stop()

	if *listPoison {
		messages, err := app.ListPoisonMessages(ctx, *poisonLimit)
		if err != nil {
			return fmt.Errorf("list poison messages: %w", err)
		}
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(messages); err != nil {
			return fmt.Errorf("encode poison messages: %w", err)
		}
		return nil
	}

	if *replayPoison {
		if err := app.StartRouter(ctx); err != nil {
			return fmt.Errorf("start router: %w", err)
		}
		count, err := app.ReplayPoison(ctx, *poisonID)
		if err != nil {
			return fmt.Errorf("replay poison messages: %w", err)
		}
		log.Printf("replayed %d poison message(s)", count)
		return nil
	}

	if !*apiOnly {
		if err := app.StartWorkers(ctx); err != nil {
			return fmt.Errorf("start workers: %w", err)
		}
	}

	if *workerOnly {
		select {
		case <-ctx.Done():
			return nil
		case err := <-app.WorkerErrors():
			return fmt.Errorf("worker failure: %w", err)
		}
	}

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app.HTTPHandler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("clinic-queue listening on %s", cfg.HTTPAddr)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
			return
		}
		serverErr <- nil
	}()

	var runErr error
	select {
	case <-ctx.Done():
	case err := <-serverErr:
		if err != nil {
			runErr = fmt.Errorf("http server error: %w", err)
		}
		stop()
	case err := <-app.WorkerErrors():
		runErr = fmt.Errorf("worker failure: %w", err)
		stop()
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http server shutdown: %v", err)
	}
	return runErr
}
