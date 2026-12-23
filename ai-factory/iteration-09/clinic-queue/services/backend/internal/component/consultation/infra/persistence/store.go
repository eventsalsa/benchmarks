package persistence

import (
	"errors"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Projections struct {
	PatientDirectory postgres.Projection
	Summaries        postgres.Projection
	FollowUps        postgres.Projection
}

type ProjectionFactory func(redacted *RedactedCodec) (Projections, error)

type Config struct {
	Pool               *pgxpool.Pool
	Env                *envelope.Envelope
	KeyStore           *encryptionpostgres.Store
	WrapEventStore     func(store.EventStore) store.EventStore
	DecorateProjection func(readModel string, projection postgres.Projection) postgres.Projection
	ProjectionFactory  ProjectionFactory
}

type Bundle struct {
	Pool                *pgxpool.Pool
	KeyStore            *encryptionpostgres.Store
	Codec               *EventCodec
	ConsultationPatient *postgres.EventRepository[any]
	Consultations       *postgres.EventRepository[any]
	FollowUps           *postgres.EventRepository[any]
	rawEvents           *storepostgres.Store
	directoryProjection postgres.Projection
	summaryProjection   postgres.Projection
}

func NewBundle(cfg Config) (*Bundle, error) {
	codec, err := NewEventCodec(cfg.Env, cfg.KeyStore)
	if err != nil {
		return nil, err
	}
	rawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "consultation.events",
		StreamHeadsTable: "consultation.stream_heads",
	})
	var eventStore store.EventStore = rawStore
	if cfg.WrapEventStore != nil {
		eventStore = cfg.WrapEventStore(eventStore)
	}
	redacted, err := NewRedactedCodec()
	if err != nil {
		return nil, err
	}
	if cfg.ProjectionFactory == nil {
		return nil, errors.New("consultation persistence: projection factory is required")
	}
	projections, err := cfg.ProjectionFactory(redacted)
	if err != nil {
		return nil, err
	}
	if projections.PatientDirectory == nil || projections.Summaries == nil || projections.FollowUps == nil {
		return nil, errors.New("consultation persistence: projection factory returned missing projections")
	}
	directoryProjection := projections.PatientDirectory
	summaryProjection := projections.Summaries
	followUpProjection := projections.FollowUps
	if cfg.DecorateProjection != nil {
		directoryProjection = cfg.DecorateProjection("consultation.consultation_patient_directory", directoryProjection)
		summaryProjection = cfg.DecorateProjection("consultation.consultation_summaries", summaryProjection)
		followUpProjection = cfg.DecorateProjection("consultation.follow_up_schedule", followUpProjection)
	}
	buildRepo := func(streamType string, projections ...postgres.Projection) (*postgres.EventRepository[any], error) {
		return postgres.NewEventRepository(postgres.EventRepositoryConfig[any]{
			DB:          cfg.Pool,
			EventStore:  eventStore,
			Reader:      rawStore,
			Codec:       codec,
			StreamType:  streamType,
			Projections: projections,
		})
	}
	patients, err := buildRepo("ConsultationPatient", directoryProjection, summaryProjection, followUpProjection)
	if err != nil {
		return nil, err
	}
	consultations, err := buildRepo("Consultation", summaryProjection)
	if err != nil {
		return nil, err
	}
	followUps, err := buildRepo("FollowUp", followUpProjection)
	if err != nil {
		return nil, err
	}
	return &Bundle{
		Pool:                cfg.Pool,
		KeyStore:            cfg.KeyStore,
		Codec:               codec,
		ConsultationPatient: patients,
		Consultations:       consultations,
		FollowUps:           followUps,
		rawEvents:           rawStore,
		directoryProjection: directoryProjection,
		summaryProjection:   summaryProjection,
	}, nil
}

func (b *Bundle) RawEventStore() *storepostgres.Store {
	return b.rawEvents
}

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return false
}
