package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"eventsalsa.dev/consumer"
)

// StartWorker starts consumer daemons and the Watermill router and waits until ready.
func (a *App) StartWorker(ctx context.Context) error {
	a.workerMu.Lock()
	if a.router == nil {
		a.workerMu.Unlock()
		return fmt.Errorf("worker components are not configured")
	}
	if a.workerActive {
		a.workerMu.Unlock()
		return fmt.Errorf("worker already started")
	}
	workerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	a.workerCancel = cancel
	a.workerDone = done
	a.workerActive = true
	a.workerErr = nil
	a.workerMu.Unlock()

	var wg sync.WaitGroup
	errCh := make(chan error, len(a.daemons)+1)
	for _, daemon := range a.daemons {
		wg.Add(1)
		go func(d *consumer.Daemon) {
			defer wg.Done()
			if err := d.Start(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
				select {
				case errCh <- err:
				default:
				}
			}
		}(daemon)
	}

	for _, daemon := range a.daemons {
		if err := daemon.WaitReady(workerCtx); err != nil {
			return a.finishWorker(cancel, done, &wg, errCh, err, true)
		}
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := a.router.Run(workerCtx); err != nil && !errors.Is(err, context.Canceled) {
			select {
			case errCh <- err:
			default:
			}
		}
	}()

	select {
	case <-a.router.Running():
	case err := <-errCh:
		return a.finishWorker(cancel, done, &wg, errCh, err, true)
	case <-workerCtx.Done():
		return a.finishWorker(cancel, done, &wg, errCh, workerCtx.Err(), true)
	}

	go a.superviseWorker(workerCtx, cancel, done, &wg, errCh)
	return nil
}

// superviseWorker escalates any runtime component failure by shutting down sibling
// components and recording the error for RunWorker/WorkerError.
func (a *App) superviseWorker(workerCtx context.Context, cancel context.CancelFunc, done chan struct{}, wg *sync.WaitGroup, errCh chan error) {
	var cause error
	select {
	case err := <-errCh:
		cause = err
	case <-workerCtx.Done():
		cause = workerCtx.Err()
	}
	_ = a.finishWorker(cancel, done, wg, errCh, cause, false)
}

// finishWorker cancels the worker context, stops daemons, closes the router, waits
// for all component goroutines, records the resulting error, and closes done.
func (a *App) finishWorker(cancel context.CancelFunc, done chan struct{}, wg *sync.WaitGroup, errCh chan error, cause error, startup bool) error {
	cancel()
	for _, d := range a.daemons {
		d.Stop()
	}
	closeErr := a.closeRouter()
	wg.Wait()
	close(errCh)

	workerErr := cause
	if !startup {
		workerErr = ignoreShutdownCancellation(workerErr)
	}
	for err := range errCh {
		if err != nil {
			workerErr = errors.Join(workerErr, err)
		}
	}
	if closeErr != nil {
		workerErr = errors.Join(workerErr, closeErr)
	}

	a.workerMu.Lock()
	a.workerActive = false
	a.workerCancel = nil
	a.workerErr = workerErr
	a.workerMu.Unlock()
	close(done)
	return workerErr
}

func ignoreShutdownCancellation(err error) error {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return nil
	}
	return err
}

// StopWorker gracefully stops consumer daemons and the router.
func (a *App) StopWorker() {
	a.workerMu.Lock()
	if !a.workerActive {
		a.workerMu.Unlock()
		return
	}
	cancel := a.workerCancel
	done := a.workerDone
	a.workerMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (a *App) closeRouter() error {
	if a.router == nil {
		return nil
	}
	if err := a.router.Close(); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// WorkerError returns the last asynchronous worker error.
func (a *App) WorkerError() error {
	a.workerMu.Lock()
	defer a.workerMu.Unlock()
	return a.workerErr
}

// RunWorker blocks while the worker processes messages and returns any runtime failure.
func (a *App) RunWorker(ctx context.Context) error {
	if err := a.StartWorker(ctx); err != nil {
		return err
	}
	a.workerMu.Lock()
	done := a.workerDone
	a.workerMu.Unlock()
	<-done
	return a.WorkerError()
}

// Close releases the database pool and keyring.
func (a *App) Close() {
	a.StopWorker()
	if a.keyring != nil {
		a.keyring.Close()
	}
	if a.pool != nil {
		a.pool.Close()
	}
}
