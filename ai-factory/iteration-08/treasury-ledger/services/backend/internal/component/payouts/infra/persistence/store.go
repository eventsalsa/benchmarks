package persistence

import (
	cqrsper "eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"treasury-ledger/backend/internal/component/payouts/domain"
)

// NewEventStore constructs the payouts PostgreSQL event store.
func NewEventStore() *storepostgres.Store {
	cfg := storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(EventsTable),
		storepostgres.WithStreamHeadsTable(StreamHeadsTable),
	)
	return storepostgres.NewStore(cfg)
}

// NewSnapshotStore constructs the payouts PostgreSQL snapshot store.
func NewSnapshotStore() *snappostgres.Store {
	cfg := snappostgres.NewStoreConfig(snappostgres.WithSnapshotsTable(SnapshotsTable))
	return snappostgres.NewStore(cfg)
}

// NewPayoutCodec constructs the eventmap-generated codec with v1 to v2 upcasting for Payout and PayoutAudit events.
func NewPayoutCodec() (cqrspostgres.EventCodec[any], error) {
	inner, err := cqrspostgres.NewEventMapCodec[any](MarshalEvent, FromESEventAs[any])
	if err != nil {
		return nil, err
	}
	return newUpcastingCodec(inner), nil
}

// NewPayoutAdapter wires the snapshotted Payout event repository.
func NewPayoutAdapter(
	db cqrspostgres.TxBeginner,
	eventStore *storepostgres.Store,
	snapshotStore *snappostgres.Store,
) (cqrsper.Adapter[domain.Payout, any], error) {
	codec, err := NewPayoutCodec()
	if err != nil {
		return cqrsper.Adapter[domain.Payout, any]{}, err
	}
	cfg := cqrspostgres.SnapshotAdapterConfig[domain.Payout, any]{
		Decider: cqrsper.Decider[domain.Payout, any]{
			Initial: domain.InitialPayout,
			Evolve:  domain.EvolvePayout,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:         db,
			EventStore: eventStore,
			Reader:     eventStore,
			Codec:      codec,
			StreamType: StreamTypePayout,
		},
		Snapshot: cqrspostgres.SnapshotConfig[domain.Payout]{
			Store:         snapshotStore,
			Codec:         snapshot.JSON[domain.Payout](),
			Policy:        NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	}
	return cqrspostgres.NewSnapshotAdapter(cfg)
}

// NewPayoutAuditAdapter wires the snapshotted PayoutAudit event repository.
func NewPayoutAuditAdapter(
	db cqrspostgres.TxBeginner,
	eventStore *storepostgres.Store,
	snapshotStore *snappostgres.Store,
) (cqrsper.Adapter[domain.PayoutAudit, any], error) {
	codec, err := NewPayoutCodec()
	if err != nil {
		return cqrsper.Adapter[domain.PayoutAudit, any]{}, err
	}
	cfg := cqrspostgres.SnapshotAdapterConfig[domain.PayoutAudit, any]{
		Decider: cqrsper.Decider[domain.PayoutAudit, any]{
			Initial: domain.InitialPayoutAudit,
			Evolve:  domain.EvolvePayoutAudit,
		},
		EventRepository: cqrspostgres.EventRepositoryConfig[any]{
			DB:         db,
			EventStore: eventStore,
			Reader:     eventStore,
			Codec:      codec,
			StreamType: StreamTypePayoutAudit,
		},
		Snapshot: cqrspostgres.SnapshotConfig[domain.PayoutAudit]{
			Store:         snapshotStore,
			Codec:         snapshot.JSON[domain.PayoutAudit](),
			Policy:        NewSnapshotPolicy(),
			SchemaVersion: 1,
		},
	}
	return cqrspostgres.NewSnapshotAdapter(cfg)
}
