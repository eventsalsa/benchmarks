package bootstrap

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	storepostgres "eventsalsa.dev/store/postgres"
)

// App is a fully wired treasury-ledger process with buses, messaging, and consumers.
type App struct {
	pool         *pgxpool.Pool
	commands     *command.Bus
	queries      *query.Bus
	channel      *gochannel.GoChannel
	router       *message.Router
	routerCancel context.CancelFunc
	daemonCancel context.CancelFunc
	rawExpenses  *storepostgres.Store
	rawPayouts   *storepostgres.Store
	daemons      []*consumer.Daemon
	stopOnce     sync.Once
	ownsPool     bool
}

// New builds and starts the application, awaiting consumer readiness before returning.
func New(ctx context.Context, cfg Config) (*App, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	app := &App{}
	if cfg.Pool != nil {
		app.pool = cfg.Pool
	} else {
		pool, err := NewPool(ctx, cfg.DatabaseURL)
		if err != nil {
			return nil, err
		}
		app.pool = pool
		app.ownsPool = true
	}
	if !cfg.SkipMigrations {
		if err := ApplyMigrations(ctx, app.pool); err != nil {
			app.Stop()
			return nil, err
		}
	}
	if err := app.initHandlers(cfg); err != nil {
		app.Stop()
		return nil, err
	}
	if cfg.DisableBackground {
		return app, nil
	}
	relay, err := app.initMessaging(ctx, cfg)
	if err != nil {
		app.Stop()
		return nil, err
	}
	if err := app.initConsumers(ctx, cfg, relay); err != nil {
		app.Stop()
		return nil, err
	}
	return app, nil
}

// Commands returns the wired command bus.
func (a *App) Commands() *command.Bus {
	return a.commands
}

// Queries returns the wired query bus.
func (a *App) Queries() *query.Bus {
	return a.queries
}

// Stop gracefully stops daemons, router, broker, and owned pool.
func (a *App) Stop() {
	a.stopOnce.Do(func() {
		if a.daemonCancel != nil {
			a.daemonCancel()
		}
		for _, daemon := range a.daemons {
			daemon.Stop()
		}
		if a.routerCancel != nil {
			a.routerCancel()
		}
		if a.router != nil {
			_ = a.router.Close()
		}
		if a.channel != nil {
			_ = a.channel.Close()
		}
		if a.ownsPool && a.pool != nil {
			a.pool.Close()
		}
	})
}
