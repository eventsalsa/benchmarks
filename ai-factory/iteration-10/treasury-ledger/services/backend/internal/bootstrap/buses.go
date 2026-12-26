package bootstrap

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercqrs "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
	transferdomain "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain"
	transfercqrs "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transferpersist "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transferproj "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
	"github.com/eventsalsa/treasury-ledger/services/backend/migrations"
)

type App struct {
	Pool     *pgxpool.Pool
	CmdBus   *command.Bus
	QueryBus *query.Bus
	Crypto   *CryptoBundle
}

func OpenPool(ctx context.Context, databaseURL string, maxConns int32) (*pgxpool.Pool, error) {
	pcfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	pcfg.MaxConns = maxConns
	pcfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	if pcfg.ConnConfig.RuntimeParams == nil {
		pcfg.ConnConfig.RuntimeParams = make(map[string]string)
	}
	pcfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"

	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, fmt.Errorf("open pgxpool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

func NewApp(ctx context.Context, cfg Config, applyMigrations bool) (*App, error) {
	pool, err := OpenPool(ctx, cfg.DatabaseURL, cfg.MaxPoolConns)
	if err != nil {
		return nil, err
	}
	if applyMigrations {
		if err := migrations.Apply(ctx, pool); err != nil {
			pool.Close()
			return nil, err
		}
	}

	crypto, err := NewCryptoBundle(cfg.KEKID, cfg.KEKKey, cfg.BlindIndexSecret)
	if err != nil {
		pool.Close()
		return nil, err
	}

	cmdObsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		pool.Close()
		return nil, err
	}
	cmdRetryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 15 * time.Millisecond,
		MaxBackoff:  150 * time.Millisecond,
		RetryIf:     cqrspostgres.IsConcurrencyConflict,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	cmdBus, err := command.NewBus(
		command.WithErrorClassifier(func(err error) error {
			classified := transfercqrs.ClassifyError(err)
			if command.IsRejected(classified) {
				return classified
			}
			return ledgercqrs.ClassifyError(err)
		}),
		command.WithMiddleware(
			cmdObsMW,
			command.DisallowNestedCommandMiddleware(),
			cmdRetryMW,
		),
	)
	if err != nil {
		pool.Close()
		return nil, err
	}

	qryObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		pool.Close()
		return nil, err
	}
	queryBus, err := query.NewBus(
		query.WithMiddleware(
			qryObsMW,
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		pool.Close()
		return nil, err
	}

	// --- Transfers context wiring ---
	tStore := transferpersist.NewEventStore()
	tSnapStore, err := transferpersist.NewSnapshotStore()
	if err != nil {
		pool.Close()
		return nil, err
	}
	tSnapCfg, err := transferpersist.NewSnapshotConfig(tSnapStore, crypto.Envelope, crypto.KeyStore)
	if err != nil {
		pool.Close()
		return nil, err
	}
	tCodec := transferpersist.NewEventCodec(crypto.CustomCodec, crypto.Envelope, crypto.KeyStore)
	tInlineProj := transferproj.NewTransferSummariesProjection(crypto.CustomCodec, crypto.Envelope, crypto.KeyStore, crypto.BlindHasher)

	tRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  tStore,
		StreamType:  transferpersist.StreamTypeTransfer,
		Codec:       tCodec,
		Projections: []cqrspostgres.Projection{tInlineProj},
	}
	tRepo, err := cqrspostgres.NewEventRepository(tRepoCfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	tAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[transferdomain.Transfer, any]{
		Decider: persistence.Decider[transferdomain.Transfer, any]{
			Initial: transferdomain.InitialTransfer,
			Evolve:  transferdomain.EvolveTransfer,
		},
		EventRepository: tRepoCfg,
		Snapshot:        *tSnapCfg,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	tHandlers := transfercqrs.NewTransferHandlers(pool, tRepo, tAdapter, tSnapStore, crypto.KeyStore, crypto.CachingKeyring)
	if err := transfercqrs.RegisterCommandHandlers(cmdBus, tHandlers); err != nil {
		pool.Close()
		return nil, err
	}
	if err := transfercqrs.RegisterQueryHandlers(queryBus, transfercqrs.NewTransferQueryHandlers(pool, crypto.Envelope, crypto.KeyStore, crypto.BlindHasher)); err != nil {
		pool.Close()
		return nil, err
	}

	// --- Ledger context wiring ---
	lStore := ledgerpersist.NewEventStore()
	lSnapStore, err := ledgerpersist.NewSnapshotStore()
	if err != nil {
		pool.Close()
		return nil, err
	}
	lSnapCfg, err := ledgerpersist.NewSnapshotConfig(lSnapStore)
	if err != nil {
		pool.Close()
		return nil, err
	}
	lCodec := ledgerpersist.NewEventCodec()
	lInlineProj := ledgerproj.NewAccountBalancesProjection()

	lRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  lStore,
		StreamType:  ledgerpersist.StreamTypeJournalEntry,
		Codec:       lCodec,
		Projections: []cqrspostgres.Projection{lInlineProj},
	}
	lAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[ledgerdomain.JournalEntry, any]{
		Decider: persistence.Decider[ledgerdomain.JournalEntry, any]{
			Initial: ledgerdomain.InitialJournalEntry,
			Evolve:  ledgerdomain.EvolveJournalEntry,
		},
		EventRepository: lRepoCfg,
		Snapshot:        *lSnapCfg,
	})
	if err != nil {
		pool.Close()
		return nil, err
	}
	if err := ledgercqrs.RegisterCommandHandlers(cmdBus, lAdapter); err != nil {
		pool.Close()
		return nil, err
	}
	if err := ledgercqrs.RegisterQueryHandlers(queryBus, ledgercqrs.NewLedgerQueryHandlers(pool)); err != nil {
		pool.Close()
		return nil, err
	}

	return &App{
		Pool:     pool,
		CmdBus:   cmdBus,
		QueryBus: queryBus,
		Crypto:   crypto,
	}, nil
}

func (a *App) Close() {
	if a.Pool != nil {
		a.Pool.Close()
	}
}
