package persistence

import (
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
)

// EventRepositories groups the reception event repositories per aggregate stream type.
type EventRepositories struct {
	Patients     *eventsalsaenc.EventRepository[v1.Event]
	QueueEntries *eventsalsaenc.EventRepository[v1.Event]
	KioskTokens  *eventsalsaenc.EventRepository[v1.Event]
}

// NewEventRepositories wires event repositories for patient, queue_entry, and kiosk_token streams.
func NewEventRepositories(
	db eventsalsaenc.TxBeginner,
	eventStore store.EventStore,
	reader store.StreamReader,
	codec *EventCodec,
	patientProjection *PatientProjection,
	queueEntryProjection *QueueEntryProjection,
) (*EventRepositories, error) {
	patients, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[v1.Event]{
		DB:          db,
		EventStore:  eventStore,
		Reader:      reader,
		Codec:       codec,
		StreamType:  "patient",
		Projections: []eventsalsaenc.Projection{patientProjection, NewQueueEraseProjection(queueEntryProjection)},
	})
	if err != nil {
		return nil, err
	}
	queueEntries, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[v1.Event]{
		DB:          db,
		EventStore:  eventStore,
		Reader:      reader,
		Codec:       codec,
		StreamType:  "queue_entry",
		Projections: []eventsalsaenc.Projection{queueEntryProjection},
	})
	if err != nil {
		return nil, err
	}
	kioskTokens, err := eventsalsaenc.NewEventRepository(eventsalsaenc.EventRepositoryConfig[v1.Event]{
		DB:         db,
		EventStore: eventStore,
		Reader:     reader,
		Codec:      codec,
		StreamType: "kiosk_token",
	})
	if err != nil {
		return nil, err
	}
	return &EventRepositories{
		Patients:     patients,
		QueueEntries: queueEntries,
		KioskTokens:  kioskTokens,
	}, nil
}

// SnapshotRepositories groups the encrypted snapshot repositories per aggregate stream type.
type SnapshotRepositories struct {
	Patients     *snapshot.Repository[domain.PatientState]
	QueueEntries *snapshot.Repository[domain.QueueEntryState]
	KioskTokens  *snapshot.Repository[domain.KioskTokenState]
}

// NewSnapshotRepositories constructs encrypted snapshot repositories for reception aggregates.
func NewSnapshotRepositories(
	reader store.StreamReader,
	snapshotStore snapshot.Store,
	keys *Keys,
) (*SnapshotRepositories, error) {
	patients, err := newPatientSnapshotRepository(reader, snapshotStore, keys)
	if err != nil {
		return nil, err
	}
	queueEntries, err := newQueueEntrySnapshotRepository(reader, snapshotStore, keys)
	if err != nil {
		return nil, err
	}
	kioskTokens, err := newKioskSnapshotRepository(reader, snapshotStore, keys)
	if err != nil {
		return nil, err
	}
	return &SnapshotRepositories{
		Patients:     patients,
		QueueEntries: queueEntries,
		KioskTokens:  kioskTokens,
	}, nil
}
