package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgercqrs "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/cqrs"
	ledgerpersistence "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	ledgerprojections "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/projections"
)

// LedgerWiring exposes ledger runtime seams so tests may decorate them.
type LedgerWiring struct {
	RawStore       *storepostgres.Store
	EventStore     store.EventStore
	KeyStore       *encpostgres.Store
	EventCodec     *ledgerpersistence.EventCodec
	AccountRepo    *cqrspostgres.EventRepository[any]
	AccountAdapter persistence.Adapter[domain.Account, any]
	JournalRepo    *cqrspostgres.EventRepository[any]
	JournalAdapter persistence.Adapter[domain.JournalEntry, any]
	CommandHandler *ledgercqrs.CommandHandlers
	QueryHandler   *ledgercqrs.QueryHandlers
}

// BuildLedgerStore creates the concrete PostgreSQL store for ledger.
func BuildLedgerStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("ledger.events"),
		storepostgres.WithStreamHeadsTable("ledger.stream_heads"),
	))
}

// BuildLedgerKeyStore creates the PostgreSQL encryption keystore for ledger.
func BuildLedgerKeyStore(env *envelope.Envelope) *encpostgres.Store {
	return encpostgres.NewStore(env, encpostgres.Config{
		Schema: "ledger",
		Table:  "encryption_keys",
	})
}

// BuildLedgerWiring constructs ledger persistence and CQRS handlers.
func BuildLedgerWiring(
	rwDB cqrspostgres.TxBeginner,
	roDB cqrspostgres.TxBeginner,
	env *envelope.Envelope,
	hasher *hash.HMACHasher,
	rawStore *storepostgres.Store,
	eventStore store.EventStore,
	accountSummaryProj cqrspostgres.Projection,
	accountBalancesProj cqrspostgres.Projection,
	ledgerEntriesProj cqrspostgres.Projection,
	accountSnapshotEvery int,
	journalSnapshotEvery int,
) (*LedgerWiring, error) {
	if rawStore == nil {
		rawStore = BuildLedgerStore()
	}
	if eventStore == nil {
		eventStore = rawStore
	}
	keyStore := BuildLedgerKeyStore(env)
	codec, err := ledgerpersistence.NewEventCodec(env, keyStore)
	if err != nil {
		return nil, fmt.Errorf("ledger event codec: %w", err)
	}
	if accountSummaryProj == nil {
		accountSummaryProj, err = ledgerprojections.NewAccountSummariesProjection(codec, hasher)
		if err != nil {
			return nil, err
		}
	}
	if accountBalancesProj == nil {
		accountBalancesProj, err = ledgerprojections.NewAccountBalancesProjection(codec)
		if err != nil {
			return nil, err
		}
	}
	if ledgerEntriesProj == nil {
		ledgerEntriesProj, err = ledgerprojections.NewLedgerEntriesProjection(codec)
		if err != nil {
			return nil, err
		}
	}

	snapStore, err := snappostgres.NewStore(snappostgres.NewStoreConfig(
		snappostgres.WithSnapshotsTable("ledger.snapshots"),
	))
	if err != nil {
		return nil, fmt.Errorf("ledger snapshot store: %w", err)
	}
	accTFs, err := ledgerpersistence.NewSnapshotTransformers(env, keyStore, ledgerpersistence.AccountKeyScope)
	if err != nil {
		return nil, fmt.Errorf("account snapshot transformers: %w", err)
	}
	jeTFs, err := ledgerpersistence.NewSnapshotTransformers(env, keyStore, ledgerpersistence.JournalEntryKeyScope)
	if err != nil {
		return nil, fmt.Errorf("journal_entry snapshot transformers: %w", err)
	}
	accEveryN, err := snapshot.EveryNEvents(int64(accountSnapshotEvery))
	if err != nil {
		return nil, fmt.Errorf("account snapshot policy: %w", err)
	}
	jeEveryN, err := snapshot.EveryNEvents(int64(journalSnapshotEvery))
	if err != nil {
		return nil, fmt.Errorf("journal_entry snapshot policy: %w", err)
	}

	accEvCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  ledgerpersistence.AccountStreamType,
		Projections: []cqrspostgres.Projection{accountSummaryProj, accountBalancesProj},
	}
	accRepo, err := cqrspostgres.NewEventRepository(accEvCfg)
	if err != nil {
		return nil, fmt.Errorf("account event repository: %w", err)
	}
	accAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Account, any]{
		Decider: persistence.Decider[domain.Account, any]{
			Initial: domain.InitialAccount,
			Evolve:  domain.EvolveAccount,
		},
		EventRepository: accEvCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Account]{
			Store:                  snapStore,
			Codec:                  snapshot.JSON[domain.Account](),
			Policy:                 accEveryN,
			SchemaVersion:          1,
			Transformers:           accTFs,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("account snapshot adapter: %w", err)
	}

	jeEvCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  ledgerpersistence.JournalEntryStreamType,
		Projections: []cqrspostgres.Projection{accountBalancesProj, ledgerEntriesProj},
	}
	jeRepo, err := cqrspostgres.NewEventRepository(jeEvCfg)
	if err != nil {
		return nil, fmt.Errorf("journal_entry event repository: %w", err)
	}
	jeAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.JournalEntry, any]{
		Decider: persistence.Decider[domain.JournalEntry, any]{
			Initial: domain.InitialJournalEntry,
			Evolve:  domain.EvolveJournalEntry,
		},
		EventRepository: jeEvCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.JournalEntry]{
			Store:                  snapStore,
			Codec:                  snapshot.JSON[domain.JournalEntry](),
			Policy:                 jeEveryN,
			SchemaVersion:          1,
			Transformers:           jeTFs,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("journal_entry snapshot adapter: %w", err)
	}

	accSnapRepo, err := snapshot.NewRepository(rawStore, snapStore, snapshot.RepositoryConfig[domain.Account]{
		Codec:         snapshot.JSON[domain.Account](),
		Initializer:   domain.InitialAccount,
		StreamType:    ledgerpersistence.AccountStreamType,
		SchemaVersion: 1,
		Transformers:  accTFs,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.Account, events []store.PersistedEvent) (domain.Account, error) {
			decoded, decErr := codec.Decode(ctx, tx, events)
			if decErr != nil {
				return state, decErr
			}
			for _, ev := range decoded {
				state = domain.EvolveAccount(state, ev)
			}
			return state, nil
		},
		SkipStreamVerification: true,
	})
	if err != nil {
		return nil, fmt.Errorf("account snapshot repository: %w", err)
	}
	jeSnapRepo, err := snapshot.NewRepository(rawStore, snapStore, snapshot.RepositoryConfig[domain.JournalEntry]{
		Codec:         snapshot.JSON[domain.JournalEntry](),
		Initializer:   domain.InitialJournalEntry,
		StreamType:    ledgerpersistence.JournalEntryStreamType,
		SchemaVersion: 1,
		Transformers:  jeTFs,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state domain.JournalEntry, events []store.PersistedEvent) (domain.JournalEntry, error) {
			decoded, decErr := codec.Decode(ctx, tx, events)
			if decErr != nil {
				return state, decErr
			}
			for _, ev := range decoded {
				state = domain.EvolveJournalEntry(state, ev)
			}
			return state, nil
		},
		SkipStreamVerification: true,
	})
	if err != nil {
		return nil, fmt.Errorf("journal_entry snapshot repository: %w", err)
	}

	cmdH, err := ledgercqrs.NewCommandHandlers(rwDB, accRepo, accAdapter, accSnapRepo, accEveryN, jeRepo, jeSnapRepo, jeEveryN)
	if err != nil {
		return nil, err
	}
	var qH *ledgercqrs.QueryHandlers
	if roDB != nil {
		qH, err = ledgercqrs.NewQueryHandlers(roDB)
		if err != nil {
			return nil, err
		}
	}

	return &LedgerWiring{
		RawStore:       rawStore,
		EventStore:     eventStore,
		KeyStore:       keyStore,
		EventCodec:     codec,
		AccountRepo:    accRepo,
		AccountAdapter: accAdapter,
		JournalRepo:    jeRepo,
		JournalAdapter: jeAdapter,
		CommandHandler: cmdH,
		QueryHandler:   qH,
	}, nil
}

// LedgerModule provides ledger wiring via Uber fx while keeping seams decoratable.
var LedgerModule = fx.Module("ledger",
	fx.Provide(
		fx.Annotate(
			BuildLedgerStore,
			fx.ResultTags(`name:"ledger_raw_store"`),
		),
		fx.Annotate(
			BuildLedgerStore,
			fx.As(new(store.EventStore)),
			fx.ResultTags(`name:"ledger_event_store"`),
		),
		fx.Annotate(
			BuildLedgerKeyStore,
			fx.ResultTags(`name:"ledger_key_store"`),
		),
		fx.Annotate(
			ledgerpersistence.NewEventCodec,
			fx.ParamTags(``, `name:"ledger_key_store"`),
		),
		fx.Annotate(
			func(codec *ledgerpersistence.EventCodec, hasher *hash.HMACHasher) (cqrspostgres.Projection, error) {
				return ledgerprojections.NewAccountSummariesProjection(codec, hasher)
			},
			fx.ResultTags(`name:"account_summaries_proj"`),
		),
		fx.Annotate(
			func(codec *ledgerpersistence.EventCodec) (cqrspostgres.Projection, error) {
				return ledgerprojections.NewAccountBalancesProjection(codec)
			},
			fx.ResultTags(`name:"account_balances_proj"`),
		),
		fx.Annotate(
			func(codec *ledgerpersistence.EventCodec) (cqrspostgres.Projection, error) {
				return ledgerprojections.NewLedgerEntriesProjection(codec)
			},
			fx.ResultTags(`name:"ledger_entries_proj"`),
		),
		fx.Annotate(
			BuildLedgerWiring,
			fx.ParamTags(
				`name:"ledger_rw_db"`,
				`name:"ledger_ro_db"`,
				``,
				``,
				`name:"ledger_raw_store"`,
				`name:"ledger_event_store"`,
				`name:"account_summaries_proj"`,
				`name:"account_balances_proj"`,
				`name:"ledger_entries_proj"`,
				`name:"account_snapshot_every"`,
				`name:"journal_snapshot_every"`,
			),
		),
	),
	fx.Invoke(func(w *LedgerWiring, cmdBus *command.Bus, queryBus *query.Bus) error {
		if err := w.CommandHandler.RegisterAll(cmdBus); err != nil {
			return err
		}
		if w.QueryHandler != nil {
			return w.QueryHandler.RegisterAll(queryBus)
		}
		return nil
	}),
)
