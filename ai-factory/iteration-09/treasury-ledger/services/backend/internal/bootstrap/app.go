package bootstrap

import (
	"context"
	"fmt"
	"sync"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/kek"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	compliancedomain "example.com/treasury-ledger/internal/component/compliance/domain"
)

// App owns the wired CQRS buses, optional consumer daemons, and message router.
type App struct {
	pool     *pgxpool.Pool
	keyring  *kek.CachingKeyring
	commands *command.Bus
	queries  *query.Bus
	daemons  []*consumer.Daemon
	router   *message.Router

	workerMu     sync.Mutex
	workerCancel context.CancelFunc
	workerDone   chan struct{}
	workerErr    error
	workerActive bool
}

// New builds the backend buses, worker daemons, and message router.
func New(ctx context.Context, cfg Config, hooks Hooks) (*App, error) {
	return newApp(ctx, cfg, hooks, true)
}

// NewServer builds the backend buses for REST serving without worker components.
func NewServer(ctx context.Context, cfg Config, hooks Hooks) (*App, error) {
	return newApp(ctx, cfg, hooks, false)
}

func newApp(ctx context.Context, cfg Config, hooks Hooks, withWorker bool) (*App, error) {
	if withWorker {
		if err := compliancedomain.ValidateThresholds(cfg.ComplianceReviewThresholds); err != nil {
			return nil, fmt.Errorf("COMPLIANCE_REVIEW_THRESHOLDS: %w", err)
		}
	}
	core, err := buildCore(ctx, cfg, hooks)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			core.close()
		}
	}()

	buses, err := buildBuses(core, hooks)
	if err != nil {
		return nil, err
	}
	app := &App{
		pool:     core.pool,
		keyring:  core.keyring,
		commands: buses.commands,
		queries:  buses.queries,
	}
	if withWorker {
		worker, err := buildWorkerComponents(core, buses.commands, cfg, hooks)
		if err != nil {
			return nil, err
		}
		app.daemons = worker.daemons
		app.router = worker.router
	}

	success = true
	return app, nil
}

// Commands returns the wired command bus for external delivery adapters.
func (a *App) Commands() *command.Bus {
	return a.commands
}

// Queries returns the wired query bus for external delivery adapters.
func (a *App) Queries() *query.Bus {
	return a.queries
}

// Pool exposes the application database pool for administrative commands.
func (a *App) Pool() *pgxpool.Pool {
	return a.pool
}
