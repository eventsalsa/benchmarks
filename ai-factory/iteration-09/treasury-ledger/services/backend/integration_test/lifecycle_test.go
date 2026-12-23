//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/treasury-ledger/internal/bootstrap"
)

func TestStartWorkerWaitReadyFailureReleasesLifecycle(t *testing.T) {
	resetDatabase(t)
	provider := newMockProvider(t)
	notifier := newMockNotifier(t)
	cfg := newTestConfig(provider, notifier)

	app, err := bootstrap.New(context.Background(), cfg, bootstrap.Hooks{})
	if err != nil {
		t.Fatalf("build app: %v", err)
	}
	// Closing the pool before startup forces daemon readiness to fail.
	app.Pool().Close()

	if err := app.StartWorker(context.Background()); err == nil {
		app.Close()
		t.Fatal("StartWorker succeeded with a closed database pool")
	}
	if app.WorkerError() == nil {
		t.Fatal("WorkerError is nil after startup failure")
	}

	done := make(chan struct{})
	go func() {
		app.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Close deadlocked after StartWorker WaitReady failure")
	}
}

func TestRunWorkerPropagatesRuntimeComponentError(t *testing.T) {
	resetDatabase(t)
	provider := newMockProvider(t)
	notifier := newMockNotifier(t)
	cfg := newTestConfig(provider, notifier)
	ctx, cancel := context.WithCancel(context.Background())

	app, err := bootstrap.New(ctx, cfg, bootstrap.Hooks{})
	if err != nil {
		cancel()
		t.Fatalf("build app: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		app.Close()
	})

	runErrCh := make(chan error, 1)
	go func() {
		runErrCh <- app.RunWorker(ctx)
	}()

	var instances int
	waitFor(t, 10*time.Second, "consumer daemon instances registered", func() bool {
		if err := app.Pool().QueryRow(ctx, `
			SELECT (SELECT COUNT(*) FROM transfers.consumer_submission_instances)
			     + (SELECT COUNT(*) FROM transfers.consumer_settlement_instances)
		`).Scan(&instances); err != nil {
			return false
		}
		return instances >= 2
	})

	// Removing registrations makes the next heartbeats report a fatal daemon error.
	if _, err := app.Pool().Exec(ctx, `
		DELETE FROM transfers.consumer_submission_instances;
		DELETE FROM transfers.consumer_settlement_instances
	`); err != nil {
		t.Fatalf("delete consumer instances: %v", err)
	}

	select {
	case err := <-runErrCh:
		if err == nil {
			t.Fatal("RunWorker returned nil after runtime component failure")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("RunWorker did not return after runtime component failure")
	}
	if app.WorkerError() == nil {
		t.Fatal("WorkerError is nil after runtime component failure")
	}
	done := make(chan struct{})
	go func() {
		app.StopWorker()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("StopWorker deadlocked after runtime component failure")
	}
}

func TestStartWorkerCancellationBeforeReadinessReleasesLifecycle(t *testing.T) {
	resetDatabase(t)
	provider := newMockProvider(t)
	notifier := newMockNotifier(t)
	cfg := newTestConfig(provider, notifier)

	app, err := bootstrap.New(context.Background(), cfg, bootstrap.Hooks{})
	if err != nil {
		t.Fatalf("build app: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err = app.StartWorker(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("StartWorker error = %v, want context.Canceled", err)
	}

	done := make(chan struct{})
	go func() {
		app.StopWorker()
		app.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("StopWorker/Close deadlocked after pre-readiness cancellation")
	}
}

func TestServerCompositionDoesNotRequireWorkerGateways(t *testing.T) {
	resetDatabase(t)
	cfg := bootstrap.Config{
		DatabaseURL: testDatabaseURL,
		KEKBase64:   testKEK,
		KEKID:       "local-v1",
	}
	ctx, cancel := context.WithCancel(context.Background())
	app, err := bootstrap.NewServer(ctx, cfg, bootstrap.Hooks{})
	if err != nil {
		cancel()
		t.Fatalf("build server app without worker gateways: %v", err)
	}
	t.Cleanup(func() {
		app.Close()
		cancel()
	})
	if app.Commands() == nil || app.Queries() == nil {
		t.Fatal("server app buses are not wired")
	}
	if err := app.StartWorker(ctx); err == nil {
		t.Fatal("StartWorker succeeded without worker components")
	}
}
