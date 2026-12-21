package bootstrap

import (
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	snapshotpostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
	consultationcqrs "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/cqrs"
	consultationpersistence "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	consultationprojections "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/projections"
)

const (
	streamTypeConsultation = "consultation"
	streamTypeFollowUp     = "follow_up"
)

type consultationModule struct {
	commandHandlers   *consultationcqrs.CommandHandlers
	queryHandlers     *consultationcqrs.QueryHandlers
	billingKeyRotator *consultationpersistence.BillingKeyRotator
}

func buildConsultationModule(
	pool *pgxpool.Pool,
	keyStore *encryptionpostgres.Store,
	env *envelope.Envelope,
	cachingKeyring *kek.CachingKeyring,
	options Options,
) (*consultationModule, error) {
	rawStore := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable("consultation.events"),
		storepostgres.WithStreamHeadsTable("consultation.stream_heads"),
	))
	storeForAggregates := eventStoreForBC("consultation", rawStore, options)
	snapshots := snapshotpostgres.NewStore(snapshotpostgres.NewStoreConfig(
		snapshotpostgres.WithSnapshotsTable("consultation.snapshots"),
	))
	codec, err := consultationpersistence.NewEventCodec(keyStore, env)
	if err != nil {
		return nil, err
	}
	summaries := consultationprojections.NewConsultationSummaries(snapshots, streamTypeConsultation)
	summariesProjection := projectForBC("consultation", summaries, options)
	followUpSchedule := consultationprojections.NewFollowUpSchedule()
	followUpProjection := projectForBC("consultation", followUpSchedule, options)

	consultationStore, err := consultationpersistence.NewAggregateStore[domain.Consultation, v1.Event](consultationpersistence.AggregateConfig[domain.Consultation, v1.Event]{
		Initial:       domain.InitialConsultation,
		Evolve:        domain.EvolveConsultation,
		DB:            pool,
		EventStore:    storeForAggregates,
		StreamType:    streamTypeConsultation,
		Codec:         codec,
		SnapshotStore: snapshots,
		SnapshotCodec: consultationpersistence.NewConsultationSnapshotCodec(keyStore, env),
		Projections:   []cqrspostgres.Projection{summariesProjection},
	})
	if err != nil {
		return nil, err
	}
	followUpStore, err := consultationpersistence.NewAggregateStore[domain.FollowUp, v1.Event](consultationpersistence.AggregateConfig[domain.FollowUp, v1.Event]{
		Initial:       domain.InitialFollowUp,
		Evolve:        domain.EvolveFollowUp,
		DB:            pool,
		EventStore:    storeForAggregates,
		StreamType:    streamTypeFollowUp,
		Codec:         codec,
		SnapshotStore: snapshots,
		SnapshotCodec: consultationpersistence.NewFollowUpSnapshotCodec(keyStore, env),
		Projections:   []cqrspostgres.Projection{followUpProjection},
	})
	if err != nil {
		return nil, err
	}

	return &consultationModule{
		commandHandlers:   consultationcqrs.NewCommandHandlers(consultationStore, followUpStore, keyStore, cachingKeyring),
		queryHandlers:     consultationcqrs.NewQueryHandlers(pool, keyStore, env),
		billingKeyRotator: consultationpersistence.NewBillingKeyRotator(pool, keyStore, cachingKeyring),
	}, nil
}
