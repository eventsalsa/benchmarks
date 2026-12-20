package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
)

const stopTimeout = 10 * time.Second

type App struct {
	CommandBus *command.Bus
	QueryBus   *query.Bus

	pool         *pgxpool.Pool
	router       *message.Router
	daemons      []*consumer.Daemon
	rawPublisher *gochannel.GoChannel
	cancel       context.CancelFunc
	wg           sync.WaitGroup
}

func New(ctx context.Context, opts Options) (*App, error) {
	resolved := withDefaults(opts)
	pool, err := NewPool(ctx, resolved.DSN, resolved.PoolMaxConns)
	if err != nil {
		return nil, err
	}
	wired, err := wireModules(ctx, resolved, pool)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &App{
		CommandBus:   wired.commandBus,
		QueryBus:     wired.queryBus,
		pool:         pool,
		router:       wired.router,
		daemons:      wired.daemons,
		rawPublisher: wired.rawPublisher,
	}, nil
}

func (a *App) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel

	routerErr := make(chan error, 1)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		if err := a.router.Run(runCtx); err != nil && !errors.Is(err, context.Canceled) {
			slog.Error("watermill router exited with error", "error", err)
			select {
			case routerErr <- err:
			default:
			}
			cancel()
		}
	}()
	select {
	case <-a.router.Running():
	case err := <-routerErr:
		cancel()
		return fmt.Errorf("start watermill router: %w", err)
	case <-ctx.Done():
		cancel()
		return ctx.Err()
	}

	for _, daemon := range a.daemons {
		instance := daemon
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			if err := instance.Start(runCtx); err != nil && !errors.Is(err, context.Canceled) {
				slog.Error("consumer daemon exited with error", "error", err)
				cancel()
			}
		}()
	}
	for _, daemon := range a.daemons {
		if err := daemon.WaitReady(ctx); err != nil {
			cancel()
			return fmt.Errorf("consumer daemon ready: %w", err)
		}
	}
	return nil
}

func (a *App) Stop(ctx context.Context) error {
	var errs []error
	if err := a.router.Close(); err != nil && !errors.Is(err, context.Canceled) {
		errs = append(errs, err)
	}
	if a.cancel != nil {
		a.cancel()
	}
	for _, daemon := range a.daemons {
		daemon.Stop()
	}
	waitCtx, cancel := context.WithTimeout(ctx, stopTimeout)
	defer cancel()
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-waitCtx.Done():
		errs = append(errs, waitCtx.Err())
	}
	if a.rawPublisher != nil {
		if err := a.rawPublisher.Close(); err != nil && !errors.Is(err, context.Canceled) {
			errs = append(errs, err)
		}
	}
	a.pool.Close()
	return errors.Join(errs...)
}
