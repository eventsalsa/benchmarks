package bootstrap

import (
	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/snapshot"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgxpool"

	consultationdomain "clinic-queue/backend/internal/component/consultation/domain"
	consultationevents "clinic-queue/backend/internal/component/consultation/domain/events/v1"
	consultationpersistence "clinic-queue/backend/internal/component/consultation/infra/persistence"
	receptionpersistence "clinic-queue/backend/internal/component/reception/infra/persistence"
)

type persistenceRuntime struct {
	receptionEventStore       *storepostgres.Store
	consultationEventStore    *storepostgres.Store
	receptionSnapshotStore    *snapshotpostgres.Store
	consultationSnapshotStore *snapshotpostgres.Store
	receptionRepos            *receptionpersistence.EventRepositories
	receptionSnapshots        *receptionpersistence.SnapshotRepositories
	consultationRepo          *eventsalsaenc.EventRepository[consultationevents.Event]
	consultationSnapshots     *snapshot.Repository[consultationdomain.ConsultationState]
	followUpRepo              *eventsalsaenc.EventRepository[consultationevents.Event]
	followUpSnapshots         *snapshot.Repository[consultationdomain.FollowUpState]
}

func newPersistenceRuntime(
	pool *pgxpool.Pool,
	crypto *cryptoRuntime,
	hasher hash.Hasher,
) (*persistenceRuntime, error) {
	receptionEventStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("reception.events"),
		storepostgres.WithStreamHeadsTable("reception.stream_heads"),
	))
	consultationEventStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("consultation.events"),
		storepostgres.WithStreamHeadsTable("consultation.stream_heads"),
	))
	receptionSnapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("reception.snapshots"),
	))
	consultationSnapshotStore := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("consultation.snapshots"),
	))

	receptionCodec, err := receptionpersistence.NewEventCodec(crypto.receptionKeys)
	if err != nil {
		return nil, err
	}
	patientProjection := receptionpersistence.NewPatientProjection(crypto.receptionKeys, hasher)
	queueProjection := receptionpersistence.NewQueueEntryProjection(crypto.receptionKeys)
	receptionRepos, err := receptionpersistence.NewEventRepositories(
		pool,
		receptionEventStore,
		receptionEventStore,
		receptionCodec,
		patientProjection,
		queueProjection,
	)
	if err != nil {
		return nil, err
	}
	receptionSnapshots, err := receptionpersistence.NewSnapshotRepositories(
		receptionEventStore,
		receptionSnapshotStore,
		crypto.receptionKeys,
	)
	if err != nil {
		return nil, err
	}

	consultationCodec, err := consultationpersistence.NewEventCodec(crypto.consultationKeys)
	if err != nil {
		return nil, err
	}
	consultationProjection := consultationpersistence.NewConsultationProjection(crypto.consultationKeys)
	followUpProjection := consultationpersistence.NewFollowUpProjection(crypto.consultationKeys)
	followUpEraseProjection := consultationpersistence.NewFollowUpEraseProjection(followUpProjection)
	consultationRepo, err := consultationpersistence.NewEventRepository(
		pool,
		consultationEventStore,
		consultationEventStore,
		consultationCodec,
		consultationProjection,
		followUpEraseProjection,
	)
	if err != nil {
		return nil, err
	}
	followUpRepo, err := consultationpersistence.NewFollowUpEventRepository(
		pool,
		consultationEventStore,
		consultationEventStore,
		consultationCodec,
		followUpProjection,
	)
	if err != nil {
		return nil, err
	}
	consultationSnapshots, err := consultationpersistence.NewSnapshotRepository(
		consultationEventStore,
		consultationSnapshotStore,
		crypto.consultationKeys,
	)
	if err != nil {
		return nil, err
	}
	followUpSnapshots, err := consultationpersistence.NewFollowUpSnapshotRepository(
		consultationEventStore,
		consultationSnapshotStore,
		crypto.consultationKeys,
	)
	if err != nil {
		return nil, err
	}

	return &persistenceRuntime{
		receptionEventStore:       receptionEventStore,
		consultationEventStore:    consultationEventStore,
		receptionSnapshotStore:    receptionSnapshotStore,
		consultationSnapshotStore: consultationSnapshotStore,
		receptionRepos:            receptionRepos,
		receptionSnapshots:        receptionSnapshots,
		consultationRepo:          consultationRepo,
		consultationSnapshots:     consultationSnapshots,
		followUpRepo:              followUpRepo,
		followUpSnapshots:         followUpSnapshots,
	}, nil
}
