package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	ledgerdomain "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgermsg "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	ledgerreactors "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/reactors"
	ledgersub "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/subscribers"
	transfersdomain "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transfersmsg "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersproj "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	transfersreactors "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/reactors"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest"
)

// App holds the wired components for both server and worker processes.
type App struct {
	Pool         *pgxpool.Pool
	TransfersCmd *command.Bus
	TransfersQry *query.Bus
	LedgerCmd    *command.Bus
	LedgerQry    *query.Bus

	TransfersStore *storepostgres.Store
	LedgerStore    *storepostgres.Store

	HTTPHandler http.Handler
	Env         *envelope.Envelope
	KeyStore    *encpostgres.Store
}

// NewPool creates a PostgreSQL connection pool sized per specs/infra.md.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	poolCfg.MaxConns = 16
	poolCfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	return pool, nil
}

// NewApp wires stores, encrypted codecs, snapshot adapters, inline projections,
// CQRS buses, and the HTTP delivery handler.
func NewApp(ctx context.Context, cfg Config) (*App, error) {
	pool, err := NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	env, keyStore, err := NewEncryption(cfg.KEKID, cfg.KEKBase64)
	if err != nil {
		pool.Close()
		return nil, err
	}

	gz, err := snapshot.Gzip()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("snapshot gzip: %w", err)
	}

	transferPolicy, err := snapshot.EveryNEvents(transferspersist.TransferSnapshotEvery)
	if err != nil {
		pool.Close()
		return nil, err
	}
	accountPolicy, err := snapshot.EveryNEvents(ledgerpersist.AccountSnapshotEvery)
	if err != nil {
		pool.Close()
		return nil, err
	}
	entryPolicy, err := snapshot.EveryNEvents(ledgerpersist.JournalEntrySnapshotEvery)
	if err != nil {
		pool.Close()
		return nil, err
	}

	// Transfers store + snapshot + adapter
	transfersCfg := transferspersist.StoreConfig()
	transfersStore := storepostgres.NewStore(&transfersCfg)
	transfersSnapStore, err := snapshotpostgres.NewStore(transferspersist.SnapshotConfig())
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("transfers snapshot store: %w", err)
	}
	transfersCodec, err := transferspersist.NewEventCodec(env, keyStore)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("transfers codec: %w", err)
	}
	transfersAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[transfersdomain.Transfer, any]{
		Decider: persistence.Decider[transfersdomain.Transfer, any]{
			Initial: transfersdomain.InitialTransfer,
			Evolve:  transfersdomain.EvolveTransfer,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          pool,
			EventStore:  transfersStore,
			Codec:       transfersCodec,
			StreamType:  transferspersist.StreamTypeTransfer,
			Projections: []cqrspostgres.Projection{transfersproj.NewTransferViewsProjection(transfersCodec)},
		},
		Snapshot: cqrspostgres.SnapshotConfig[transfersdomain.Transfer]{
			Store:                  transfersSnapStore,
			Codec:                  snapshot.JSON[transfersdomain.Transfer](),
			Policy:                 transferPolicy,
			Transformers:           []snapshot.PayloadTransformer{gz, transferspersist.SnapshotEncryptTransformer(env, keyStore)},
			SchemaVersion:          transferspersist.TransferSnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("transfers adapter: %w", err)
	}

	// Ledger store + snapshots + adapters
	ledgerCfg := ledgerpersist.StoreConfig()
	ledgerStore := storepostgres.NewStore(&ledgerCfg)
	ledgerSnapStore, err := snapshotpostgres.NewStore(ledgerpersist.SnapshotConfig())
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ledger snapshot store: %w", err)
	}
	ledgerCodec, err := ledgerpersist.NewEventCodec(env, keyStore)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ledger codec: %w", err)
	}
	balancesProj := ledgerproj.NewAccountBalancesProjection(ledgerCodec)
	entriesProj := ledgerproj.NewLedgerEntriesProjection()

	accountAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[ledgerdomain.Account, any]{
		Decider: persistence.Decider[ledgerdomain.Account, any]{
			Initial: ledgerdomain.InitialAccount,
			Evolve:  ledgerdomain.EvolveAccount,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          pool,
			EventStore:  ledgerStore,
			Codec:       ledgerCodec,
			StreamType:  ledgerpersist.StreamTypeAccount,
			Projections: []cqrspostgres.Projection{balancesProj},
		},
		Snapshot: cqrspostgres.SnapshotConfig[ledgerdomain.Account]{
			Store:                  ledgerSnapStore,
			Codec:                  snapshot.JSON[ledgerdomain.Account](),
			Policy:                 accountPolicy,
			Transformers:           []snapshot.PayloadTransformer{gz, ledgerpersist.SnapshotEncryptTransformer(env, keyStore)},
			SchemaVersion:          ledgerpersist.SnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("account adapter: %w", err)
	}

	entryAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[ledgerdomain.JournalEntry, any]{
		Decider: persistence.Decider[ledgerdomain.JournalEntry, any]{
			Initial: ledgerdomain.InitialJournalEntry,
			Evolve:  ledgerdomain.EvolveJournalEntry,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          pool,
			EventStore:  ledgerStore,
			Codec:       ledgerCodec,
			StreamType:  ledgerpersist.StreamTypeJournalEntry,
			Projections: []cqrspostgres.Projection{balancesProj, entriesProj},
		},
		Snapshot: cqrspostgres.SnapshotConfig[ledgerdomain.JournalEntry]{
			Store:                  ledgerSnapStore,
			Codec:                  snapshot.JSON[ledgerdomain.JournalEntry](),
			Policy:                 entryPolicy,
			Transformers:           []snapshot.PayloadTransformer{gz},
			SchemaVersion:          ledgerpersist.SnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
		SingleTx: true,
	})
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("journal entry adapter: %w", err)
	}

	// Build CQRS buses with required middleware ordering.
	transfersCmd, err := newCommandBus(transferscqrs.ClassifyError, transferscqrs.IsRetryable)
	if err != nil {
		pool.Close()
		return nil, err
	}
	if err := transferscqrs.RegisterCommandHandlers(transfersCmd, transfersAdapter); err != nil {
		pool.Close()
		return nil, err
	}
	transfersQry, err := newQueryBus()
	if err != nil {
		pool.Close()
		return nil, err
	}
	if err := transferscqrs.RegisterQueryHandlers(transfersQry, pool); err != nil {
		pool.Close()
		return nil, err
	}

	ledgerCmd, err := newCommandBus(ledgercqrs.ClassifyError, ledgercqrs.IsRetryable)
	if err != nil {
		pool.Close()
		return nil, err
	}
	if err := ledgercqrs.RegisterCommandHandlers(ledgerCmd, accountAdapter, entryAdapter); err != nil {
		pool.Close()
		return nil, err
	}
	ledgerQry, err := newQueryBus()
	if err != nil {
		pool.Close()
		return nil, err
	}
	if err := ledgercqrs.RegisterQueryHandlers(ledgerQry, pool); err != nil {
		pool.Close()
		return nil, err
	}

	restHandler := rest.NewHandler(transfersCmd, transfersQry, ledgerCmd, ledgerQry)
	httpHandler, err := rest.NewHTTPHandler(restHandler, cfg.APIAuthToken, cfg.PaymentWebhookSecret)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return &App{
		Pool:           pool,
		TransfersCmd:   transfersCmd,
		TransfersQry:   transfersQry,
		LedgerCmd:      ledgerCmd,
		LedgerQry:      ledgerQry,
		TransfersStore: transfersStore,
		LedgerStore:    ledgerStore,
		HTTPHandler:    httpHandler,
		Env:            env,
		KeyStore:       keyStore,
	}, nil
}

// RunWorkers starts the transfers and ledger consumer daemons, JetStream relays,
// and the ledger SettlementPolicy subscriber router until ctx is canceled or a loop fails.
func (a *App) RunWorkers(ctx context.Context, natsURL string, logger *slog.Logger) error {
	nc, _, err := transfersmsg.EnsureJetStream(natsURL)
	if err != nil {
		return err
	}
	defer nc.Close()

	wmLogger := watermill.NewSlogLogger(logger)
	pub, err := transfersmsg.NewJetStreamPublisher(natsURL, wmLogger)
	if err != nil {
		return err
	}
	defer func() { _ = pub.Close() }()

	// Transfers consumer daemon (TransferSettled -> NATS JetStream)
	transfersReg := consumer.NewRegistry()
	if err := transfersReg.AddReactor(
		transfersreactors.NewTransferSettledRelay(pub),
		consumer.OnEventTypes("TransferSettled"),
	); err != nil {
		return fmt.Errorf("register transfers relay: %w", err)
	}
	transfersDaemon, err := consumer.New(
		a.Pool,
		a.TransfersStore,
		transfersReg,
		append(transferspersist.ConsumerOptions(), consumer.WithLogger(slogConsumerLogger{logger: logger}))...,
	)
	if err != nil {
		return fmt.Errorf("create transfers daemon: %w", err)
	}

	// Ledger consumer daemon (JournalEntryPosted -> NATS JetStream notification)
	ledgerReg := consumer.NewRegistry()
	if err := ledgerReg.AddReactor(
		ledgerreactors.NewNotificationRelay(pub),
		consumer.OnEventTypes("JournalEntryPosted"),
	); err != nil {
		return fmt.Errorf("register ledger relay: %w", err)
	}
	ledgerDaemon, err := consumer.New(
		a.Pool,
		a.LedgerStore,
		ledgerReg,
		append(ledgerpersist.ConsumerOptions(), consumer.WithLogger(slogConsumerLogger{logger: logger}))...,
	)
	if err != nil {
		return fmt.Errorf("create ledger daemon: %w", err)
	}

	// Watermill router subscribing to TransferSettled -> SettlementPolicy -> ledger.PostTransferEntry
	settlementSub := ledgersub.NewSettlementPolicySubscriber(a.LedgerCmd)
	router, err := ledgermsg.NewRouter(natsURL, pub, settlementSub.Handle, wmLogger)
	if err != nil {
		return err
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	errCh := make(chan error, 3)
	go func() { errCh <- transfersDaemon.Start(runCtx) }()
	go func() { errCh <- ledgerDaemon.Start(runCtx) }()
	go func() { errCh <- router.Run(runCtx) }()

	// Wait for first exit or cancellation; cancel siblings on any fatal error.
	select {
	case <-ctx.Done():
		cancel()
		return nil
	case err := <-errCh:
		cancel()
		return err
	}
}

func newCommandBus(classify func(error) error, retryIf func(error) bool) (*command.Bus, error) {
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	disallowMW := command.DisallowNestedCommandMiddleware()
	classifyMW, err := command.ErrorClassifierMiddleware(classify)
	if err != nil {
		return nil, err
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 4,
		BaseBackoff: 25 * time.Millisecond,
		MaxBackoff:  250 * time.Millisecond,
		RetryIf:     retryIf,
	})
	if err != nil {
		return nil, err
	}
	return command.NewBus(command.WithMiddleware(obsMW, disallowMW, classifyMW, retryMW))
}

func newQueryBus() (*query.Bus, error) {
	obsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	return query.NewBus(query.WithMiddleware(
		obsMW,
		query.DisallowInCommandMiddleware(),
	))
}

type slogConsumerLogger struct {
	logger *slog.Logger
}

func (l slogConsumerLogger) Debug(ctx context.Context, msg string, args ...any) {
	l.logger.DebugContext(ctx, msg, args...)
}
func (l slogConsumerLogger) Info(ctx context.Context, msg string, args ...any) {
	l.logger.InfoContext(ctx, msg, args...)
}
func (l slogConsumerLogger) Warn(ctx context.Context, msg string, args ...any) {
	l.logger.WarnContext(ctx, msg, args...)
}
func (l slogConsumerLogger) Error(ctx context.Context, msg string, args ...any) {
	l.logger.ErrorContext(ctx, msg, args...)
}
