package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"treasury-ledger/backend/internal/bootstrap"
)

const workerRunnerCount = 4

func main() {
	if err := run(); err != nil {
		slog.Error("worker exited with error", "error", err)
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

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	errCh := make(chan error, workerRunnerCount)
	var wg sync.WaitGroup

	start := func(name string, run func(context.Context) error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runErr := run(runCtx)
			if runErr != nil {
				errCh <- fmt.Errorf("%s: %w", name, runErr)
			}
			cancelRun()
		}()
	}

	start("router", app.Router.Run)
	start("outbox forwarder", app.Forwarder.Run)
	start("expenses consumer", app.ExpensesDaemon.Start)
	start("payouts consumer", app.PayoutsDaemon.Start)

	<-runCtx.Done()
	wg.Wait()
	close(errCh)

	var runErr error
	for err := range errCh {
		runErr = errors.Join(runErr, err)
	}
	return runErr
}
