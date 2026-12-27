package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// Dependencies groups explicit persistence dependencies for ledger command & query handlers.
type Dependencies struct {
	RWDB                    cqrspostgres.TxBeginner
	RODB                    cqrspostgres.TxBeginner
	EventStore              store.EventStore
	StreamReader            store.StreamReader
	SnapshotStore           snapshot.Store
	Codec                   cqrspostgres.EventCodec[any]
	AccountProjections      []cqrspostgres.Projection
	JournalEntryProjections []cqrspostgres.Projection
	AccountSnapshotEvery    int64
	EntrySnapshotEvery      int64
}

// LedgerRuntime bundles wired repositories and snapshot repositories for Account and JournalEntry.
type LedgerRuntime struct {
	RWDB              cqrspostgres.TxBeginner
	RODB              cqrspostgres.TxBeginner
	AccountRepo       *cqrspostgres.EventRepository[any]
	AccountAdapter    persistence.Adapter[domain.Account, any]
	AccountSnapRepo   *snapshot.Repository[domain.Account]
	AccountSnapPolicy snapshot.Policy
	EntryRepo         *cqrspostgres.EventRepository[any]
	EntrySnapRepo     *snapshot.Repository[domain.JournalEntry]
	EntrySnapPolicy   snapshot.Policy
}

// NewLedgerRuntime constructs repositories and snapshot adapters for both ledger aggregates.
func NewLedgerRuntime(deps Dependencies) (*LedgerRuntime, error) {
	if deps.RWDB == nil || deps.RODB == nil {
		return nil, errors.New("ledger cqrs: RWDB and RODB must not be nil")
	}
	if deps.EventStore == nil || deps.SnapshotStore == nil || deps.Codec == nil {
		return nil, errors.New("ledger cqrs: event store, snapshot store, and codec are required")
	}
	reader := deps.StreamReader
	if reader == nil {
		r, ok := deps.EventStore.(store.StreamReader)
		if !ok {
			return nil, errors.New("ledger cqrs: StreamReader is required when EventStore does not implement store.StreamReader")
		}
		reader = r
	}
	acctEvery := deps.AccountSnapshotEvery
	if acctEvery <= 0 {
		acctEvery = ledgerpersist.SnapshotEveryAccount
	}
	entryEvery := deps.EntrySnapshotEvery
	if entryEvery <= 0 {
		entryEvery = ledgerpersist.SnapshotEveryJournalEntry
	}
	acctPolicy, err := snapshot.EveryNEvents(acctEvery)
	if err != nil {
		return nil, err
	}
	entryPolicy, err := snapshot.EveryNEvents(entryEvery)
	if err != nil {
		return nil, err
	}
	gzTF, err := ledgerpersist.NewGzipTransformers()
	if err != nil {
		return nil, err
	}
	decoder, err := ledgerpersist.NewEventDecoder()
	if err != nil {
		return nil, err
	}

	acctEvCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          deps.RWDB,
		EventStore:  deps.EventStore,
		Codec:       deps.Codec,
		StreamType:  ledgerpersist.StreamTypeAccount,
		Projections: deps.AccountProjections,
	}
	acctRepo, err := cqrspostgres.NewEventRepository(acctEvCfg)
	if err != nil {
		return nil, err
	}
	acctAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Account, any]{
		Decider: persistence.Decider[domain.Account, any]{
			Initial: domain.InitialAccount,
			Evolve:  domain.EvolveAccount,
		},
		EventRepository: acctEvCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Account]{
			Store:                  deps.SnapshotStore,
			Codec:                  snapshot.JSON[domain.Account](),
			Policy:                 acctPolicy,
			SchemaVersion:          ledgerpersist.SnapshotSchemaVersion,
			Transformers:           gzTF,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return nil, err
	}
	acctSnapRepo, err := snapshot.NewRepository(reader, deps.SnapshotStore, snapshot.RepositoryConfig[domain.Account]{
		Codec:       snapshot.JSON[domain.Account](),
		Initializer: domain.InitialAccount,
		ApplyBatch: func(_ context.Context, _ pgx.Tx, state domain.Account, events []store.PersistedEvent) (domain.Account, error) {
			for i := range events {
				ev, decErr := decoder.Decode(events[i])
				if decErr != nil {
					return state, decErr
				}
				state = domain.EvolveAccount(state, ev)
			}
			return state, nil
		},
		StreamType:             ledgerpersist.StreamTypeAccount,
		Transformers:           gzTF,
		SchemaVersion:          ledgerpersist.SnapshotSchemaVersion,
		SkipStreamVerification: true,
	})
	if err != nil {
		return nil, err
	}

	entryEvCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          deps.RWDB,
		EventStore:  deps.EventStore,
		Codec:       deps.Codec,
		StreamType:  ledgerpersist.StreamTypeJournalEntry,
		Projections: deps.JournalEntryProjections,
	}
	entryRepo, err := cqrspostgres.NewEventRepository(entryEvCfg)
	if err != nil {
		return nil, err
	}
	entrySnapRepo, err := snapshot.NewRepository(reader, deps.SnapshotStore, snapshot.RepositoryConfig[domain.JournalEntry]{
		Codec:       snapshot.JSON[domain.JournalEntry](),
		Initializer: domain.InitialJournalEntry,
		ApplyBatch: func(_ context.Context, _ pgx.Tx, state domain.JournalEntry, events []store.PersistedEvent) (domain.JournalEntry, error) {
			for i := range events {
				ev, decErr := decoder.Decode(events[i])
				if decErr != nil {
					return state, decErr
				}
				state = domain.EvolveJournalEntry(state, ev)
			}
			return state, nil
		},
		StreamType:             ledgerpersist.StreamTypeJournalEntry,
		Transformers:           gzTF,
		SchemaVersion:          ledgerpersist.SnapshotSchemaVersion,
		SkipStreamVerification: true,
	})
	if err != nil {
		return nil, err
	}

	return &LedgerRuntime{
		RWDB:              deps.RWDB,
		RODB:              deps.RODB,
		AccountRepo:       acctRepo,
		AccountAdapter:    acctAdapter,
		AccountSnapRepo:   acctSnapRepo,
		AccountSnapPolicy: acctPolicy,
		EntryRepo:         entryRepo,
		EntrySnapRepo:     entrySnapRepo,
		EntrySnapPolicy:   entryPolicy,
	}, nil
}
