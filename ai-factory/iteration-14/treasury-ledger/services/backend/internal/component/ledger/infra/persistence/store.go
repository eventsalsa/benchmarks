package persistence

import (
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
)

// NewEventStore returns a schema-isolated PostgreSQL event store for ledger.
func NewEventStore() *storepostgres.Store {
	return storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(EventsTable),
		storepostgres.WithStreamHeadsTable(StreamHeadsTable),
	))
}

// NewSnapshotStore returns a schema-isolated PostgreSQL snapshot store for ledger.
func NewSnapshotStore() (*snapshotpostgres.Store, error) {
	return snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable(SnapshotsTable),
	))
}

// NewDLQ returns a schema-isolated PostgreSQL DLQ store for ledger.
func NewDLQ() (*dlqpostgres.DLQ, error) {
	return dlqpostgres.New(
		dlqpostgres.WithEntriesTable(DLQEntriesTable),
		dlqpostgres.WithArchiveTable(DLQArchiveTable),
	)
}

// NewEventCodec wraps eventmap-gen's MarshalEvent and FromESEvent as a cqrspostgres.EventCodec.
func NewEventCodec() (cqrspostgres.EventCodec[any], error) {
	return cqrspostgres.NewEventMapCodec(MarshalEvent, FromESEvent)
}

// NewGzipTransformers returns Gzip payload compression transformers for ledger snapshots.
func NewGzipTransformers() ([]snapshot.PayloadTransformer, error) {
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, err
	}
	return []snapshot.PayloadTransformer{gz}, nil
}
