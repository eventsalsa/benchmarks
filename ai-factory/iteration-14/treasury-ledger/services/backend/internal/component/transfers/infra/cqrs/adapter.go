package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	transferpersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// Dependencies groups explicit persistence dependencies for transfers command & query handlers.
type Dependencies struct {
	RWDB           cqrspostgres.TxBeginner
	RODB           cqrspostgres.TxBeginner
	EventStore     store.EventStore
	SnapshotStore  snapshot.Store
	Codec          *transferpersist.TransferEventCodec
	Projections    []cqrspostgres.Projection
	KeyStore       *encpostgres.Store
	Envelope       *envelope.Envelope
	CachingKeyring *kek.CachingKeyring
	SnapshotEvery  int64
}

// TransferRuntime bundles the wired EventRepository and SnapshotAdapter for Transfer commands.
type TransferRuntime struct {
	RWDB           cqrspostgres.TxBeginner
	RODB           cqrspostgres.TxBeginner
	Repo           *cqrspostgres.EventRepository[any]
	Adapter        persistence.Adapter[domain.Transfer, any]
	SnapStore      snapshot.Store
	KeyStore       *encpostgres.Store
	CachingKeyring *kek.CachingKeyring
}

// NewTransferRuntime constructs the Transfer EventRepository and SnapshotAdapter.
func NewTransferRuntime(deps Dependencies) (*TransferRuntime, error) {
	if deps.RWDB == nil || deps.RODB == nil {
		return nil, errors.New("transfers cqrs: RWDB and RODB must not be nil")
	}
	if deps.EventStore == nil || deps.SnapshotStore == nil || deps.Codec == nil || deps.KeyStore == nil || deps.Envelope == nil {
		return nil, errors.New("transfers cqrs: event store, snapshot store, codec, envelope, and key store are required")
	}
	every := deps.SnapshotEvery
	if every <= 0 {
		every = transferpersist.SnapshotEveryTransfer
	}
	policy, err := snapshot.EveryNEvents(every)
	if err != nil {
		return nil, err
	}
	transformers, err := transferpersist.NewTransferSnapshotTransformers(
		deps.Envelope,
		deps.KeyStore,
	)
	if err != nil {
		return nil, err
	}

	evCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          deps.RWDB,
		EventStore:  deps.EventStore,
		Codec:       deps.Codec,
		StreamType:  transferpersist.StreamTypeTransfer,
		Projections: deps.Projections,
	}
	repo, err := cqrspostgres.NewEventRepository(evCfg)
	if err != nil {
		return nil, err
	}
	adapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Transfer, any]{
		Decider: persistence.Decider[domain.Transfer, any]{
			Initial: domain.InitialTransfer,
			Evolve:  domain.EvolveTransfer,
		},
		EventRepository: evCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Transfer]{
			Store:                  deps.SnapshotStore,
			Codec:                  transferpersist.NewTransferSnapshotCodec(),
			Policy:                 policy,
			SchemaVersion:          transferpersist.SnapshotSchemaVersion,
			Transformers:           transformers,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return nil, err
	}

	return &TransferRuntime{
		RWDB:           deps.RWDB,
		RODB:           deps.RODB,
		Repo:           repo,
		Adapter:        adapter,
		SnapStore:      deps.SnapshotStore,
		KeyStore:       deps.KeyStore,
		CachingKeyring: deps.CachingKeyring,
	}, nil
}
