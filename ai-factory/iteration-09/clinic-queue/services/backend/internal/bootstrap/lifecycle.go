package bootstrap

import (
	"context"
	"fmt"
)

func (a *App) WorkerErrors() <-chan error {
	return a.workerErr
}

func (a *App) StartRouter(parent context.Context) error {
	a.workerMu.Lock()
	defer a.workerMu.Unlock()
	if a.workerCancel != nil || a.routerCancel != nil {
		return fmt.Errorf("workers already started")
	}
	ctx, cancel := context.WithCancel(parent)
	if err := a.startRouterLocked(ctx); err != nil {
		cancel()
		return err
	}
	a.routerCancel = cancel
	return nil
}

func (a *App) StartWorkers(parent context.Context) error {
	a.workerMu.Lock()
	defer a.workerMu.Unlock()
	if a.workerCancel != nil || a.routerCancel != nil {
		return fmt.Errorf("workers already started")
	}
	ctx, cancel := context.WithCancel(parent)
	if err := a.startRouterLocked(ctx); err != nil {
		cancel()
		return err
	}
	a.workerWG.Add(1)
	go func() {
		defer a.workerWG.Done()
		if err := a.messaging.daemon.Start(ctx); ctx.Err() == nil {
			a.reportWorkerError("consumer daemon", err)
		}
	}()
	if err := a.messaging.daemon.WaitReady(ctx); err != nil {
		cancel()
		a.messaging.daemon.Stop()
		a.workerWG.Wait()
		return fmt.Errorf("start consumer daemon: %w", err)
	}
	a.workerCancel = cancel
	return nil
}

func (a *App) startRouterLocked(ctx context.Context) error {
	routerErr := make(chan error, 1)
	a.workerWG.Add(1)
	go func() {
		defer a.workerWG.Done()
		err := a.messaging.router.Run(ctx)
		if ctx.Err() == nil {
			a.reportWorkerError("watermill router", err)
		}
		select {
		case routerErr <- err:
		default:
		}
	}()
	select {
	case <-a.messaging.router.Running():
		return nil
	case err := <-routerErr:
		a.workerWG.Wait()
		if err != nil {
			return fmt.Errorf("start watermill router: %w", err)
		}
		return fmt.Errorf("watermill router stopped before becoming ready")
	case <-ctx.Done():
		a.workerWG.Wait()
		return ctx.Err()
	}
}

func (a *App) reportWorkerError(name string, err error) {
	if err == nil {
		err = fmt.Errorf("%s stopped unexpectedly", name)
	} else {
		err = fmt.Errorf("%s stopped: %w", name, err)
	}
	select {
	case a.workerErr <- err:
	default:
	}
}

func (a *App) Stop() {
	a.stopOnce.Do(func() {
		a.workerMu.Lock()
		cancel := a.workerCancel
		routerCancel := a.routerCancel
		a.workerCancel = nil
		a.routerCancel = nil
		a.workerMu.Unlock()
		if cancel != nil {
			cancel()
		}
		if routerCancel != nil {
			routerCancel()
		}
		if a.messaging != nil {
			if a.messaging.daemon != nil {
				a.messaging.daemon.Stop()
			}
			if a.messaging.router != nil {
				_ = a.messaging.router.Close()
			}
			if a.messaging.rawPublisher != nil {
				_ = a.messaging.rawPublisher.Close()
			}
		}
		a.workerWG.Wait()
		if a.pool != nil {
			a.pool.Close()
		}
		if a.cryptoCleanup != nil {
			a.cryptoCleanup()
		}
	})
}
