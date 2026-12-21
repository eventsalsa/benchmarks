package persistence

import (
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
)

const (
	// StreamType identifies Payout aggregate streams.
	StreamType = "Payout"
	// SnapshotSchemaVersion is the active Payout snapshot payload schema.
	SnapshotSchemaVersion = 1
)

// NewEventStore builds the schema-qualified Payout event store.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("payouts.events"),
		storepostgres.WithStreamHeadsTable("payouts.stream_heads"),
	))
}

// NewSnapshotStore builds the schema-qualified Payout snapshot store.
func NewSnapshotStore() *snapshotpostgres.Store {
	return snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("payouts.snapshots"),
	))
}

// NewAdapter wires the Payout Event-Sourced snapshot adapter.
func NewAdapter(
	db cqrspostgres.TxBeginner,
	eventStore store.EventStore,
) (persistence.Adapter[domain.Payout, domain.Event], error) {
	codec, err := cqrspostgres.NewEventMapCodec[domain.Event](
		MarshalEvent,
		func(pe store.PersistedEvent) (domain.Event, error) {
			return DecodeEvent(pe)
		},
	)
	if err != nil {
		return persistence.Adapter[domain.Payout, domain.Event]{}, err
	}

	return cqrspostgres.NewSnapshotAdapter[domain.Payout, domain.Event](
		cqrspostgres.SnapshotAdapterConfig[domain.Payout, domain.Event]{
			Decider: persistence.Decider[domain.Payout, domain.Event]{
				Initial: domain.Initial,
				Evolve:  domain.Evolve,
			},
			EventRepository: cqrspostgres.EventRepositoryConfig[domain.Event]{
				DB:         db,
				EventStore: eventStore,
				Codec:      codec,
				StreamType: StreamType,
			},
			Snapshot: cqrspostgres.SnapshotConfig[domain.Payout]{
				Store:         NewSnapshotStore(),
				Codec:         snapshot.JSON[domain.Payout](),
				Policy:        snapshot.EveryNEvents(domain.SnapshotEvery),
				SchemaVersion: SnapshotSchemaVersion,
			},
		},
	)
}
