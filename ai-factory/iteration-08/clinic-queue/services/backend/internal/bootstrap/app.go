// Package bootstrap is the composition root wiring the clinic-queue server.
package bootstrap

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5/pgxpool"
)

// App owns the wired runtime resources for the unified server.
type App struct {
	cfg         Config
	pool        *pgxpool.Pool
	crypto      *cryptoRuntime
	commandBus  *command.Bus
	queryBus    *query.Bus
	messaging   *messagingRuntime
	httpHandler http.Handler
}

// New constructs the wired application and applies embedded migrations.
func New(ctx context.Context, cfg Config) (*App, error) {
	pool, err := openPool(ctx, cfg)
	if err != nil {
		return nil, err
	}
	crypto, err := newCryptoRuntime(cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	persistenceRuntime, err := newPersistenceRuntime(pool, crypto, crypto.hasher)
	if err != nil {
		crypto.Close()
		pool.Close()
		return nil, err
	}
	busRuntime, err := newBusRuntime(pool, crypto, persistenceRuntime)
	if err != nil {
		crypto.Close()
		pool.Close()
		return nil, err
	}
	messagingRuntime, err := newMessagingRuntime(cfg, pool, crypto, persistenceRuntime, busRuntime.commandBus)
	if err != nil {
		crypto.Close()
		pool.Close()
		return nil, err
	}
	httpHandler, err := newHTTPHandler(cfg, busRuntime)
	if err != nil {
		_ = messagingRuntime.router.Close()
		_ = messagingRuntime.pubSub.Close()
		crypto.Close()
		pool.Close()
		return nil, err
	}
	return &App{
		cfg:         cfg,
		pool:        pool,
		crypto:      crypto,
		commandBus:  busRuntime.commandBus,
		queryBus:    busRuntime.queryBus,
		messaging:   messagingRuntime,
		httpHandler: httpHandler,
	}, nil
}

// CommandBus returns the wired CQRS command bus.
func (a *App) CommandBus() *command.Bus {
	return a.commandBus
}

// QueryBus returns the wired CQRS query bus.
func (a *App) QueryBus() *query.Bus {
	return a.queryBus
}

// HTTPHandler returns the generated ogen HTTP handler.
func (a *App) HTTPHandler() http.Handler {
	return a.httpHandler
}

// Pool returns the shared PostgreSQL pool.
func (a *App) Pool() *pgxpool.Pool {
	return a.pool
}

// Run starts the Watermill router, consumer daemon, and HTTP server until ctx is canceled.
func (a *App) Run(ctx context.Context) (runErr error) {
	runCtx, cancel := context.WithCancel(ctx)
	routerErr := make(chan error, 1)
	go func() {
		routerErr <- a.messaging.router.Run(runCtx)
	}()
	routerExited := false

	daemonStarted := false
	daemonExited := false
	var daemonErr chan error
	var httpServer *http.Server
	var httpErr chan error
	httpExited := false

	defer func() {
		cancel()
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelShutdown()

		if httpServer != nil {
			_ = httpServer.Shutdown(shutdownCtx)
		}
		_ = a.messaging.router.Close()
		if daemonStarted {
			a.messaging.daemon.Stop()
		}
		if !routerExited {
			select {
			case <-routerErr:
			case <-shutdownCtx.Done():
			}
		}
		if daemonStarted && !daemonExited {
			select {
			case <-daemonErr:
			case <-shutdownCtx.Done():
			}
		}
		if httpErr != nil && !httpExited {
			select {
			case <-httpErr:
			case <-shutdownCtx.Done():
			}
		}
		if a.messaging.pubSub != nil {
			_ = a.messaging.pubSub.Close()
		}
		a.closeResources()
	}()

	select {
	case <-a.messaging.router.Running():
	case err := <-routerErr:
		routerExited = true
		return err
	case <-ctx.Done():
		return nil
	}

	daemonErr = make(chan error, 1)
	daemonStarted = true
	go func() {
		daemonErr <- a.messaging.daemon.Start(runCtx)
	}()
	if err := a.messaging.daemon.WaitReady(runCtx); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}

	listener, err := net.Listen("tcp", a.cfg.HTTPAddr)
	if err != nil {
		return err
	}
	httpServer = &http.Server{
		Handler:           a.httpHandler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	httpErr = make(chan error, 1)
	go func() {
		serveErr := httpServer.Serve(listener)
		if errors.Is(serveErr, http.ErrServerClosed) {
			serveErr = nil
		}
		httpErr <- serveErr
	}()

	select {
	case <-ctx.Done():
	case err := <-routerErr:
		routerExited = true
		runErr = err
		cancel()
	case err := <-daemonErr:
		daemonExited = true
		runErr = err
		cancel()
	case err := <-httpErr:
		httpExited = true
		runErr = err
		cancel()
	}
	return runErr
}

func (a *App) closeResources() {
	a.crypto.Close()
	a.pool.Close()
}
