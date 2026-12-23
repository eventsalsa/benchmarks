package persistence

import (
	"errors"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Projections struct {
	PatientDirectory postgres.Projection
	QueueBoard       postgres.Projection
	KioskCredentials postgres.Projection
}

type ProjectionFactory func(codec *EventCodec, redacted *RedactedCodec, hasher *hash.HMACHasher) (Projections, error)

type Config struct {
	Pool               *pgxpool.Pool
	Env                *envelope.Envelope
	KeyStore           *encryptionpostgres.Store
	HMACKey            []byte
	WrapEventStore     func(store.EventStore) store.EventStore
	DecorateProjection func(readModel string, projection postgres.Projection) postgres.Projection
	ProjectionFactory  ProjectionFactory
}

type Bundle struct {
	Pool                 *pgxpool.Pool
	KeyStore             *encryptionpostgres.Store
	Codec                *EventCodec
	Hasher               *hash.HMACHasher
	Patients             *postgres.EventRepository[any]
	QueueEntries         *postgres.EventRepository[any]
	KioskCredentials     *postgres.EventRepository[any]
	rawEvents            *storepostgres.Store
	patientProjection    postgres.Projection
	queueProjection      postgres.Projection
	credentialProjection postgres.Projection
}

func NewBundle(cfg Config) (*Bundle, error) {
	codec, err := NewEventCodec(cfg.Env, cfg.KeyStore)
	if err != nil {
		return nil, err
	}
	hasher := hash.NewHMACHasher(cfg.HMACKey)
	rawStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      "reception.events",
		StreamHeadsTable: "reception.stream_heads",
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
		return nil, errors.New("reception persistence: projection factory is required")
	}
	projections, err := cfg.ProjectionFactory(codec, redacted, hasher)
	if err != nil {
		return nil, err
	}
	if projections.PatientDirectory == nil || projections.QueueBoard == nil || projections.KioskCredentials == nil {
		return nil, errors.New("reception persistence: projection factory returned missing projections")
	}
	patientProjection := projections.PatientDirectory
	queueProjection := projections.QueueBoard
	credentialProjection := projections.KioskCredentials
	if cfg.DecorateProjection != nil {
		patientProjection = cfg.DecorateProjection("reception.patient_directory", patientProjection)
		queueProjection = cfg.DecorateProjection("reception.queue_board", queueProjection)
		credentialProjection = cfg.DecorateProjection("reception.kiosk_credentials", credentialProjection)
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
	patients, err := buildRepo("Patient", patientProjection)
	if err != nil {
		return nil, err
	}
	queueEntries, err := buildRepo("QueueEntry", queueProjection)
	if err != nil {
		return nil, err
	}
	credentials, err := buildRepo("KioskCredential", credentialProjection)
	if err != nil {
		return nil, err
	}
	return &Bundle{
		Pool:                 cfg.Pool,
		KeyStore:             cfg.KeyStore,
		Codec:                codec,
		Hasher:               hasher,
		Patients:             patients,
		QueueEntries:         queueEntries,
		KioskCredentials:     credentials,
		rawEvents:            rawStore,
		patientProjection:    patientProjection,
		queueProjection:      queueProjection,
		credentialProjection: credentialProjection,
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
