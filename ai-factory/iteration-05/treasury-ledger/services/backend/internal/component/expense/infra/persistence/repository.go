package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
)

const (
	snapshotEveryN     = 5
	snapshotSchemaVer  = 2
	snapshotsTableName = "expense.snapshots"
)

type Repository struct {
	adapter persistence.Adapter[domain.State, any]
}

func NewRepository(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
	projection cqrspostgres.Projection,
) (*Repository, error) {
	codec, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return nil, err
	}
	snapStore := snapshotpostgres.NewStore(
		snapshotpostgres.NewStoreConfig(snapshotpostgres.WithSnapshotsTable(snapshotsTableName)),
	)
	adapter, err := cqrspostgres.NewSnapshotAdapter[domain.State, any](cqrspostgres.SnapshotAdapterConfig[domain.State, any]{
		Decider: persistence.Decider[domain.State, any]{
			Initial: domain.Initial,
			Evolve:  domain.Evolve,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:          db,
			EventStore:  eventStore,
			Codec:       codec,
			StreamType:  domain.StreamType,
			Projections: []cqrspostgres.Projection{projection},
		},
		Snapshot: cqrspostgres.SnapshotConfig[domain.State]{
			Store:         snapStore,
			Codec:         snapshot.JSON[domain.State](),
			Policy:        snapshot.EveryNEvents(snapshotEveryN),
			SchemaVersion: snapshotSchemaVer,
			Upcasters: map[int]snapshot.Upcaster{
				1: UpcastSnapshotV1ToV2,
			},
			FailOnSnapshotSaveError: false,
		},
	})
	if err != nil {
		return nil, err
	}
	return &Repository{adapter: adapter}, nil
}

func (r *Repository) Adapter() persistence.Adapter[domain.State, any] {
	return r.adapter
}
