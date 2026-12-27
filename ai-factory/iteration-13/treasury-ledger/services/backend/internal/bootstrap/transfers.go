package bootstrap

import (
	"fmt"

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

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferscqrs "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/cqrs"
	transferspersistence "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	transfersprojections "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/projections"
)

// TransfersDeps carries the runtime pools and snapshot cadence for the transfers BC.
type TransfersDeps struct {
	fx.In
	RWDB          cqrspostgres.TxBeginner `name:"transfers_rw_db"`
	RODB          cqrspostgres.TxBeginner `name:"transfers_ro_db"`
	Envelope      *envelope.Envelope
	SnapshotEvery int `name:"transfer_snapshot_every"`
}

// TransfersWiring exposes transfers runtime seams so tests may decorate them.
type TransfersWiring struct {
	RawStore       *storepostgres.Store
	EventStore     store.EventStore
	KeyStore       *encpostgres.Store
	EventCodec     *transferspersistence.EventCodec
	SummaryProj    cqrspostgres.Projection
	EventRepo      *cqrspostgres.EventRepository[any]
	Adapter        persistence.Adapter[domain.Transfer, any]
	CommandHandler *transferscqrs.CommandHandlers
	QueryHandler   *transferscqrs.QueryHandlers
}

// BuildTransfersStore creates the concrete PostgreSQL store for transfers.
func BuildTransfersStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("transfers.events"),
		storepostgres.WithStreamHeadsTable("transfers.stream_heads"),
	))
}

// BuildTransfersKeyStore creates the PostgreSQL encryption keystore for transfers.
func BuildTransfersKeyStore(env *envelope.Envelope) *encpostgres.Store {
	return encpostgres.NewStore(env, encpostgres.Config{
		Schema: "transfers",
		Table:  "encryption_keys",
	})
}

// BuildTransfersWiring constructs transfers persistence and CQRS handlers.
// Callers may wrap eventStore or summaryProj (e.g. test-only choreo trace decorators).
func BuildTransfersWiring(
	rwDB cqrspostgres.TxBeginner,
	roDB cqrspostgres.TxBeginner,
	env *envelope.Envelope,
	hasher *hash.HMACHasher,
	rawStore *storepostgres.Store,
	eventStore store.EventStore,
	summaryProj cqrspostgres.Projection,
	snapshotEvery int,
	approvalThreshold int64,
) (*TransfersWiring, error) {
	if rawStore == nil {
		rawStore = BuildTransfersStore()
	}
	if eventStore == nil {
		eventStore = rawStore
	}
	keyStore := BuildTransfersKeyStore(env)
	codec, err := transferspersistence.NewEventCodec(env, keyStore)
	if err != nil {
		return nil, fmt.Errorf("transfers event codec: %w", err)
	}
	if summaryProj == nil {
		summaryProj, err = transfersprojections.NewTransferSummariesProjection(codec)
		if err != nil {
			return nil, err
		}
	}

	snapStore, err := snappostgres.NewStore(snappostgres.NewStoreConfig(
		snappostgres.WithSnapshotsTable("transfers.snapshots"),
	))
	if err != nil {
		return nil, fmt.Errorf("transfers snapshot store: %w", err)
	}
	tfs, err := transferspersistence.NewSnapshotTransformers(env, keyStore, transferspersistence.TransferKeyScope)
	if err != nil {
		return nil, fmt.Errorf("transfers snapshot transformers: %w", err)
	}
	everyN, err := snapshot.EveryNEvents(int64(snapshotEvery))
	if err != nil {
		return nil, fmt.Errorf("transfers snapshot policy: %w", err)
	}

	evCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  eventStore,
		Codec:       codec,
		StreamType:  transferspersistence.TransferStreamType,
		Projections: []cqrspostgres.Projection{summaryProj},
	}
	repo, err := cqrspostgres.NewEventRepository(evCfg)
	if err != nil {
		return nil, fmt.Errorf("transfers event repository: %w", err)
	}
	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Transfer, any]{
		Decider: persistence.Decider[domain.Transfer, any]{
			Initial: domain.InitialTransfer,
			Evolve:  domain.EvolveTransfer,
		},
		EventRepository: evCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Transfer]{
			Store:                  snapStore,
			Codec:                  snapshot.JSON[domain.Transfer](),
			Policy:                 everyN,
			SchemaVersion:          1,
			Transformers:           tfs,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("transfers snapshot adapter: %w", err)
	}

	cmdH, err := transferscqrs.NewCommandHandlers(rwDB, repo, adapter, hasher, approvalThreshold)
	if err != nil {
		return nil, err
	}
	var qH *transferscqrs.QueryHandlers
	if roDB != nil {
		qH, err = transferscqrs.NewQueryHandlers(roDB)
		if err != nil {
			return nil, err
		}
	}

	return &TransfersWiring{
		RawStore:       rawStore,
		EventStore:     eventStore,
		KeyStore:       keyStore,
		EventCodec:     codec,
		SummaryProj:    summaryProj,
		EventRepo:      repo,
		Adapter:        adapter,
		CommandHandler: cmdH,
		QueryHandler:   qH,
	}, nil
}

// TransfersModule provides transfers wiring via Uber fx while keeping seams decoratable.
var TransfersModule = fx.Module("transfers",
	fx.Provide(
		fx.Annotate(
			BuildTransfersStore,
			fx.ResultTags(`name:"transfers_raw_store"`),
		),
		fx.Annotate(
			BuildTransfersStore,
			fx.As(new(store.EventStore)),
			fx.ResultTags(`name:"transfers_event_store"`),
		),
		fx.Annotate(
			BuildTransfersKeyStore,
			fx.ResultTags(`name:"transfers_key_store"`),
		),
		fx.Annotate(
			transferspersistence.NewEventCodec,
			fx.ParamTags(``, `name:"transfers_key_store"`),
		),
		fx.Annotate(
			func(codec *transferspersistence.EventCodec) (cqrspostgres.Projection, error) {
				return transfersprojections.NewTransferSummariesProjection(codec)
			},
			fx.ResultTags(`name:"transfer_summaries_proj"`),
		),
		fx.Annotate(
			BuildTransfersWiring,
			fx.ParamTags(
				`name:"transfers_rw_db"`,
				`name:"transfers_ro_db"`,
				``,
				``,
				`name:"transfers_raw_store"`,
				`name:"transfers_event_store"`,
				`name:"transfer_summaries_proj"`,
				`name:"transfer_snapshot_every"`,
				`name:"transfer_approval_threshold_minor"`,
			),
		),
	),
	fx.Invoke(func(w *TransfersWiring, cmdBus *command.Bus, queryBus *query.Bus) error {
		if err := w.CommandHandler.RegisterAll(cmdBus); err != nil {
			return err
		}
		if w.QueryHandler != nil {
			return w.QueryHandler.RegisterAll(queryBus)
		}
		return nil
	}),
)
