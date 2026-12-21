package bootstrap

import (
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	receptioncqrs "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	receptionkiosk "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/kiosk"
	receptionpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	receptionprojections "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/projections"
)

const (
	streamTypePatient    = "patient"
	streamTypeQueueEntry = "queue_entry"
)

type receptionModule struct {
	rawEventStore   *storepostgres.Store
	commandHandlers *receptioncqrs.CommandHandlers
	queryHandlers   *receptioncqrs.QueryHandlers
	kiosk           *receptionkiosk.Service
}

func buildReceptionModule(
	pool *pgxpool.Pool,
	keyStore *encryptionpostgres.Store,
	env *envelope.Envelope,
	cachingKeyring *kek.CachingKeyring,
	hasher hash.Hasher,
	options Options,
) (*receptionModule, error) {
	rawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("reception.events"),
		storepostgres.WithStreamHeadsTable("reception.stream_heads"),
	))
	storeForAggregates := eventStoreForBC("reception", rawStore, options)

	snapshots := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("reception.snapshots"),
	))
	codec, err := receptionpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		return nil, err
	}

	patientDirectory := receptionprojections.NewPatientDirectory(codec, keyStore, hasher, snapshots, streamTypePatient)
	queueBoard := receptionprojections.NewQueueBoard()
	patientProjection := projectForBC("reception", patientDirectory, options)
	queueProjection := projectForBC("reception", queueBoard, options)

	patientStore, err := receptionpersistence.NewAggregateStore[domain.Patient, v1.Event](receptionpersistence.AggregateConfig[domain.Patient, v1.Event]{
		Initial:       domain.InitialPatient,
		Evolve:        domain.EvolvePatient,
		DB:            pool,
		EventStore:    storeForAggregates,
		StreamType:    streamTypePatient,
		Codec:         codec,
		SnapshotStore: snapshots,
		SnapshotCodec: receptionpersistence.NewPatientSnapshotCodec(keyStore, env),
		Projections:   []cqrspostgres.Projection{patientProjection},
	})
	if err != nil {
		return nil, err
	}
	queueEntryStore, err := receptionpersistence.NewAggregateStore[domain.QueueEntry, v1.Event](receptionpersistence.AggregateConfig[domain.QueueEntry, v1.Event]{
		Initial:       domain.InitialQueueEntry,
		Evolve:        domain.EvolveQueueEntry,
		DB:            pool,
		EventStore:    storeForAggregates,
		StreamType:    streamTypeQueueEntry,
		Codec:         codec,
		SnapshotStore: snapshots,
		SnapshotCodec: receptionpersistence.NewQueueEntrySnapshotCodec(keyStore, env),
		Projections:   []cqrspostgres.Projection{queueProjection},
	})
	if err != nil {
		return nil, err
	}

	return &receptionModule{
		rawEventStore:   rawStore,
		commandHandlers: receptioncqrs.NewCommandHandlers(patientStore, queueEntryStore, keyStore, cachingKeyring),
		queryHandlers:   receptioncqrs.NewQueryHandlers(pool),
		kiosk:           receptionkiosk.NewService(pool, keyStore, env, cachingKeyring),
	}, nil
}
