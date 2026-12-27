package persistence

import (
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v2"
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

// NewEventDecoder constructs the generated eventmap-gen upcasting Decoder (v1 -> v2).
func NewEventDecoder() (*Decoder, error) {
	return NewDecoder(Upcasters{
		JournalEntryPostedV1ToV2: func(old eventsv1.JournalEntryPosted) (eventsv2.JournalEntryPosted, error) {
			return eventsv2.UpcastJournalEntryPostedV1ToV2(old), nil
		},
	})
}

// NewEventCodec wraps eventmap-gen's MarshalEvent and upcasting Decoder as a cqrspostgres.EventCodec.
func NewEventCodec() (cqrspostgres.EventCodec[any], error) {
	dec, err := NewEventDecoder()
	if err != nil {
		return nil, err
	}
	return cqrspostgres.NewEventMapCodec(MarshalEvent, dec.Decode)
}

// NewGzipTransformers returns Gzip payload compression transformers for ledger snapshots.
func NewGzipTransformers() ([]snapshot.PayloadTransformer, error) {
	gz, err := snapshot.Gzip()
	if err != nil {
		return nil, err
	}
	return []snapshot.PayloadTransformer{gz}, nil
}
