package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snapshotpg "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepg "eventsalsa.dev/store/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	consdomain "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	conscqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	conspersist "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	consproj "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/projections"
	conssub "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	conscmd "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consqry "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	recdomain "github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	recpersist "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recproj "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/projections"
	recreactors "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/reactors"
	reccmd "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	recqry "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
)

type cmdHandlerFunc[C any] func(context.Context, C) error

func (f cmdHandlerFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

type qryHandlerFunc[Q any, R any] func(context.Context, Q) (R, error)

func (f qryHandlerFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// Hooks allows integration test suites to wrap real production adapters for choreography tracing
// without introducing any choreo imports into production code.
type Hooks struct {
	CommandTraceMiddleware command.Middleware

	WrapReceptionStore     func(raw *storepg.Store) store.EventStore
	WrapConsultationsStore func(raw *storepg.Store) store.EventStore

	WrapPatientProfilesProjection    func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapQueueBoardProjection         func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapClinicianQueueViewProjection func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapKioskCredentialsProjection   func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapCalledTicketsProjection      func(cqrspostgres.Projection) cqrspostgres.Projection
	WrapConsultationSummariesProject func(cqrspostgres.Projection) cqrspostgres.Projection

	WrapKioskErasureReactor     func(consumer.Reactor) consumer.Reactor
	WrapIntegrationRelayReactor func(consumer.Reactor) consumer.Reactor
	WrapIntegrationPublisher    func(recreactors.Publisher) recreactors.Publisher

	OnPatientCalledACL func(ctx context.Context, fn func(context.Context) error) error
	OnPatientErasedACL func(ctx context.Context, fn func(context.Context) error) error

	StartFromBeginning bool
}

// App holds the wired runtime components for clinic-queue.
type App struct {
	Pool                *pgxpool.Pool
	NATSConn            *nats.Conn
	JS                  nats.JetStreamContext
	CommandBus          *command.Bus
	QueryBus            *query.Bus
	ReceptionDaemon     *consumer.Daemon
	InboundACL          *conssub.InboundACL
	CachingKeyring      *kek.CachingKeyring
	PatientAdapter      persistence.Adapter[recdomain.Patient, any]
	PatientSnapshotRepo *snapshot.Repository[recdomain.Patient]
	Logger              *slog.Logger
}

// Build constructs and wires the complete clinic-queue application.
func Build(ctx context.Context, cfg Config, logger *slog.Logger, hooks *Hooks) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if hooks == nil {
		hooks = &Hooks{}
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	poolCfg.MinConns = 2
	poolCfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}

	nc, err := nats.Connect(cfg.NATSURL)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := nc.JetStream()
	if err != nil {
		nc.Close()
		pool.Close()
		return nil, fmt.Errorf("jetstream context: %w", err)
	}
	if err := conssub.EnsureStreams(js); err != nil {
		nc.Close()
		pool.Close()
		return nil, fmt.Errorf("ensure jetstream streams: %w", err)
	}

	// Encryption hierarchy: local AES-256 KEK -> CachingKeyring (TTL 30s, max 1024) -> Envelope -> PG store.
	innerKR, err := local.NewKeyringFromMap(map[string][]byte{"local-v1": cfg.MasterKey}, "local-v1")
	if err != nil {
		nc.Close()
		pool.Close()
		return nil, fmt.Errorf("create local keyring: %w", err)
	}
	cachingKR, err := kek.NewCachingKeyring(innerKR, kek.CacheConfig{
		TTL:        30 * time.Second,
		MaxEntries: 1024,
	})
	if err != nil {
		nc.Close()
		pool.Close()
		return nil, fmt.Errorf("create caching keyring: %w", err)
	}
	env := envelope.New(cachingKR, aesgcm.New())
	keyStore := encryptionpg.NewStore(env, encryptionpg.Config{})
	hasher, err := hash.NewHMACHasher(cfg.BlindIndexKey)
	if err != nil {
		nc.Close()
		pool.Close()
		return nil, fmt.Errorf("create hmac hasher: %w", err)
	}

	// Command & Query buses with canonical middleware ordering.
	obsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	errClassMW, err := command.ErrorClassifierMiddleware(func(err error) error {
		if c := reccqrs.ClassifyError(err); c != nil {
			return c
		}
		return conscqrs.ClassifyError(err)
	})
	if err != nil {
		return nil, err
	}
	retryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  200 * time.Millisecond,
		RetryIf: func(err error) bool {
			return errors.Is(err, store.ErrOptimisticConcurrency)
		},
	})
	if err != nil {
		return nil, err
	}
	cmdMW := []command.Middleware{
		obsMW,
		command.DisallowNestedCommandMiddleware(),
	}
	if hooks.CommandTraceMiddleware != nil {
		cmdMW = append(cmdMW, hooks.CommandTraceMiddleware)
	}
	cmdMW = append(cmdMW, errClassMW, retryMW)
	cmdBus, err := command.NewBus(command.WithMiddleware(cmdMW...))
	if err != nil {
		return nil, err
	}

	qObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	qryBus, err := query.NewBus(query.WithMiddleware(qObsMW, query.DisallowInCommandMiddleware()))
	if err != nil {
		return nil, err
	}

	every5, err := snapshot.EveryNEvents(5)
	if err != nil {
		return nil, err
	}
	every20, err := snapshot.EveryNEvents(20)
	if err != nil {
		return nil, err
	}

	// ---- Reception bounded context ----
	recRawStore := storepg.NewStore(storepg.NewStoreConfig(
		storepg.WithEventsTable(recpersist.EventsTable),
		storepg.WithStreamHeadsTable(recpersist.StreamHeadsTable),
	))
	var recStore store.EventStore = recRawStore
	if hooks.WrapReceptionStore != nil {
		recStore = hooks.WrapReceptionStore(recRawStore)
	}
	recSnapStore, err := snapshotpg.NewStore(snapshotpg.NewStoreConfig(
		snapshotpg.WithSnapshotsTable(recpersist.SnapshotsTable),
	))
	if err != nil {
		return nil, fmt.Errorf("reception snapshot store: %w", err)
	}
	recCodec, err := recpersist.NewEventCodec(keyStore, env)
	if err != nil {
		return nil, err
	}
	recRedactedCodec, err := recpersist.NewRedactedCodec()
	if err != nil {
		return nil, err
	}

	var ppProj cqrspostgres.Projection = recproj.NewPatientProfilesProjection(recCodec, recSnapStore, hasher)
	if hooks.WrapPatientProfilesProjection != nil {
		ppProj = hooks.WrapPatientProfilesProjection(ppProj)
	}
	var qbProj cqrspostgres.Projection = recproj.NewQueueBoardProjection(recRedactedCodec)
	if hooks.WrapQueueBoardProjection != nil {
		qbProj = hooks.WrapQueueBoardProjection(qbProj)
	}
	var cqvProj cqrspostgres.Projection = recproj.NewClinicianQueueViewProjection(recRedactedCodec)
	if hooks.WrapClinicianQueueViewProjection != nil {
		cqvProj = hooks.WrapClinicianQueueViewProjection(cqvProj)
	}
	var kcProj cqrspostgres.Projection = recproj.NewKioskCredentialsProjection(recRedactedCodec)
	if hooks.WrapKioskCredentialsProjection != nil {
		kcProj = hooks.WrapKioskCredentialsProjection(kcProj)
	}

	patientRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		Reader:      recRawStore,
		StreamType:  recdomain.PatientStreamType,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{ppProj},
	}
	patientRepo, err := cqrspostgres.NewEventRepository(patientRepoCfg)
	if err != nil {
		return nil, err
	}
	queueRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		Reader:      recRawStore,
		StreamType:  recdomain.ClinicQueueStreamType,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{qbProj, cqvProj},
	}
	queueRepo, err := cqrspostgres.NewEventRepository(queueRepoCfg)
	if err != nil {
		return nil, err
	}
	kioskRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		Reader:      recRawStore,
		StreamType:  recdomain.KioskCredentialStreamType,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{kcProj},
	}
	kioskRepo, err := cqrspostgres.NewEventRepository(kioskRepoCfg)
	if err != nil {
		return nil, err
	}

	patientTransformers, err := recpersist.PatientSnapshotTransformers(keyStore, env)
	if err != nil {
		return nil, fmt.Errorf("patient snapshot transformers: %w", err)
	}
	patientSnapRepo, err := snapshot.NewRepository(recRawStore, recSnapStore, snapshot.RepositoryConfig[recdomain.Patient]{
		StreamType:    recdomain.PatientStreamType,
		Codec:         snapshot.JSON[recdomain.Patient](),
		Transformers:  patientTransformers,
		SchemaVersion: recpersist.SnapshotSchemaVersion,
		Initializer:   recdomain.InitialPatient,
		ApplyBatch: func(ctx context.Context, tx pgx.Tx, state recdomain.Patient, events []store.PersistedEvent) (recdomain.Patient, error) {
			decoded, err := recCodec.Decode(ctx, tx, events)
			if err != nil {
				return state, err
			}
			for _, ev := range decoded {
				state = recdomain.EvolvePatient(state, ev)
			}
			return state, nil
		},
		SkipStreamVerification: true,
	})
	if err != nil {
		return nil, fmt.Errorf("patient snapshot repository: %w", err)
	}
	patientAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[recdomain.Patient, any]{
		EventRepository: patientRepoCfg,
		Decider: persistence.Decider[recdomain.Patient, any]{
			Initial: recdomain.InitialPatient,
			Evolve:  recdomain.EvolvePatient,
		},
		Snapshot: cqrspostgres.SnapshotConfig[recdomain.Patient]{
			Store:         recSnapStore,
			Codec:         snapshot.JSON[recdomain.Patient](),
			Transformers:  patientTransformers,
			Policy:        every5,
			SchemaVersion: recpersist.SnapshotSchemaVersion,
		},
	})
	if err != nil {
		return nil, err
	}

	queueAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[recdomain.ClinicQueue, any]{
		EventRepository: queueRepoCfg,
		Decider: persistence.Decider[recdomain.ClinicQueue, any]{
			Initial: recdomain.InitialClinicQueue,
			Evolve:  recdomain.EvolveClinicQueue,
		},
		Snapshot: cqrspostgres.SnapshotConfig[recdomain.ClinicQueue]{
			Store:         recSnapStore,
			Codec:         snapshot.JSON[recdomain.ClinicQueue](),
			Policy:        every20,
			SchemaVersion: recpersist.SnapshotSchemaVersion,
		},
	})
	if err != nil {
		return nil, err
	}
	kioskAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[recdomain.KioskCredential, any]{
		EventRepository: kioskRepoCfg,
		Decider: persistence.Decider[recdomain.KioskCredential, any]{
			Initial: recdomain.InitialKioskCredential,
			Evolve:  recdomain.EvolveKioskCredential,
		},
		Snapshot: cqrspostgres.SnapshotConfig[recdomain.KioskCredential]{
			Store:         recSnapStore,
			Codec:         snapshot.JSON[recdomain.KioskCredential](),
			Policy:        every5,
			SchemaVersion: recpersist.SnapshotSchemaVersion,
		},
	})
	if err != nil {
		return nil, err
	}

	patientH := reccqrs.NewPatientHandlers(pool, patientRepo, patientSnapRepo, keyStore, cachingKR, recCodec, hasher)
	queueH := reccqrs.NewQueueHandlers(pool, queueRepo, queueAdapter)
	kioskH := reccqrs.NewKioskHandlers(pool, kioskRepo, kioskAdapter)

	for _, err := range []error{
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.RegisterPatient](patientH.HandleRegisterPatient)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.ErasePatientPersonalData](patientH.HandleErasePatientPersonalData)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.CheckInPatient](queueH.HandleCheckInPatient)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.CallNextPatient](queueH.HandleCallNextPatient)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.CancelTicket](queueH.HandleCancelTicket)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.RecordNoShow](queueH.HandleRecordNoShow)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.IssueKioskCredential](kioskH.HandleIssueKioskCredential)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.VerifyKioskCredential](kioskH.HandleVerifyKioskCredential)),
		command.Register(cmdBus, cmdHandlerFunc[*reccmd.RevokeKioskCredential](kioskH.HandleRevokeKioskCredential)),
		command.Register(cmdBus, cmdHandlerFunc[recdomain.RevokeKioskCredential](kioskH.HandleRevokeDomain)),
		query.Register(qryBus, qryHandlerFunc[*recqry.GetPatient, *recqry.PatientView](patientH.HandleGetPatient)),
		query.Register(qryBus, qryHandlerFunc[*recqry.GetQueueBoard, *recqry.QueueBoardView](queueH.HandleGetQueueBoard)),
		query.Register(qryBus, qryHandlerFunc[*recqry.GetClinicianQueue, *recqry.ClinicianQueueView](queueH.HandleGetClinicianQueue)),
		query.Register(qryBus, qryHandlerFunc[*recqry.GetKioskCredential, *recqry.KioskCredentialView](kioskH.HandleGetKioskCredential)),
	} {
		if err != nil {
			return nil, fmt.Errorf("register reception handler: %w", err)
		}
	}

	// ---- Consultations bounded context ----
	consRawStore := storepg.NewStore(storepg.NewStoreConfig(
		storepg.WithEventsTable(conspersist.EventsTable),
		storepg.WithStreamHeadsTable(conspersist.StreamHeadsTable),
	))
	var consStore store.EventStore = consRawStore
	if hooks.WrapConsultationsStore != nil {
		consStore = hooks.WrapConsultationsStore(consRawStore)
	}
	consSnapStore, err := snapshotpg.NewStore(snapshotpg.NewStoreConfig(
		snapshotpg.WithSnapshotsTable(conspersist.SnapshotsTable),
	))
	if err != nil {
		return nil, fmt.Errorf("consultations snapshot store: %w", err)
	}
	consCodec, err := conspersist.NewEventCodec(keyStore, env)
	if err != nil {
		return nil, err
	}

	var ctProj cqrspostgres.Projection = consproj.NewCalledTicketsProjection(consCodec)
	if hooks.WrapCalledTicketsProjection != nil {
		ctProj = hooks.WrapCalledTicketsProjection(ctProj)
	}
	var csProj cqrspostgres.Projection = consproj.NewConsultationSummariesProjection(consCodec, consSnapStore)
	if hooks.WrapConsultationSummariesProject != nil {
		csProj = hooks.WrapConsultationSummariesProject(csProj)
	}

	ticketRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  consStore,
		Reader:      consRawStore,
		StreamType:  consdomain.TicketEligibilityStreamType,
		Codec:       consCodec,
		Projections: []cqrspostgres.Projection{ctProj},
	}
	consRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  consStore,
		Reader:      consRawStore,
		StreamType:  consdomain.ConsultationStreamType,
		Codec:       consCodec,
		Projections: []cqrspostgres.Projection{csProj},
	}
	consRepo, err := cqrspostgres.NewEventRepository(consRepoCfg)
	if err != nil {
		return nil, err
	}

	ticketAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[consdomain.TicketEligibility, any]{
		EventRepository: ticketRepoCfg,
		Decider: persistence.Decider[consdomain.TicketEligibility, any]{
			Initial: consdomain.InitialTicketEligibility,
			Evolve:  consdomain.EvolveTicketEligibility,
		},
		Snapshot: cqrspostgres.SnapshotConfig[consdomain.TicketEligibility]{
			Store:         consSnapStore,
			Codec:         snapshot.JSON[consdomain.TicketEligibility](),
			Policy:        every5,
			SchemaVersion: conspersist.SnapshotSchemaVersion,
		},
	})
	if err != nil {
		return nil, err
	}
	consAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[consdomain.Consultation, any]{
		EventRepository: consRepoCfg,
		Decider: persistence.Decider[consdomain.Consultation, any]{
			Initial: consdomain.InitialConsultation,
			Evolve:  consdomain.EvolveConsultation,
		},
		Snapshot: cqrspostgres.SnapshotConfig[consdomain.Consultation]{
			Store:         consSnapStore,
			Codec:         conspersist.NewConsultationSnapshotCodec(keyStore, env),
			Policy:        every5,
			SchemaVersion: conspersist.SnapshotSchemaVersion,
		},
	})
	if err != nil {
		return nil, err
	}

	consH := conscqrs.NewHandlers(pool, ticketAdapter, consRepo, consAdapter, keyStore, consCodec)
	for _, err := range []error{
		command.Register(cmdBus, cmdHandlerFunc[consdomain.RecordCalledTicket](consH.HandleRecordCalledTicket)),
		command.Register(cmdBus, cmdHandlerFunc[*conscmd.StartConsultation](consH.HandleStartConsultation)),
		command.Register(cmdBus, cmdHandlerFunc[*conscmd.RecordConsultationNotes](consH.HandleRecordNotes)),
		command.Register(cmdBus, cmdHandlerFunc[*conscmd.RecordConsultationOutcome](consH.HandleRecordOutcome)),
		command.Register(cmdBus, cmdHandlerFunc[*conscmd.CompleteConsultation](consH.HandleCompleteConsultation)),
		command.Register(cmdBus, cmdHandlerFunc[consdomain.EraseConsultationPatientData](consH.HandleEraseConsultationPatientData)),
		query.Register(qryBus, qryHandlerFunc[*consqry.GetConsultation, *consqry.ConsultationView](consH.HandleGetConsultation)),
		query.Register(qryBus, qryHandlerFunc[*consqry.ListConsultationsByPatient, *consqry.ConsultationListView](consH.HandleListConsultationsByPatient)),
	} {
		if err != nil {
			return nil, fmt.Errorf("register consultations handler: %w", err)
		}
	}

	// ---- Reception Consumer Daemon (KioskErasurePolicy + NATS IntegrationRelay) ----
	reg := consumer.NewRegistry()
	var kioskReactor consumer.Reactor = recreactors.NewKioskErasurePolicyReactor(pool, recRedactedCodec, cmdBus, logger)
	if hooks.WrapKioskErasureReactor != nil {
		kioskReactor = hooks.WrapKioskErasureReactor(kioskReactor)
	}
	var pub recreactors.Publisher = recreactors.NewJetStreamPublisher(js)
	if hooks.WrapIntegrationPublisher != nil {
		pub = hooks.WrapIntegrationPublisher(pub)
	}
	var relayReactor consumer.Reactor = recreactors.NewIntegrationRelayReactor(recRedactedCodec, pub, logger)
	if hooks.WrapIntegrationRelayReactor != nil {
		relayReactor = hooks.WrapIntegrationRelayReactor(relayReactor)
	}

	startOpts := []consumer.RegistrationOption{}
	if hooks.StartFromBeginning {
		startOpts = append(startOpts, consumer.WithStartFromBeginning())
	}
	if err := reg.AddReactor(kioskReactor, append([]consumer.RegistrationOption{
		consumer.OnEventTypes("PatientPersonalDataErased"),
		consumer.WithMaxRetries(3),
	}, startOpts...)...); err != nil {
		return nil, err
	}
	if err := reg.AddReactor(relayReactor, append([]consumer.RegistrationOption{
		consumer.OnEventTypes("PatientCalled", "PatientPersonalDataErased"),
		consumer.WithMaxRetries(3),
	}, startOpts...)...); err != nil {
		return nil, err
	}

	recDaemon, err := consumer.New(pool, recRawStore, reg,
		consumer.WithInstancesTable(recpersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(recpersist.ConsumerAssignmentsTable),
		consumer.WithCheckpointsTable(recpersist.ConsumerCheckpointsTable),
		consumer.WithLeaderLeasesTable(recpersist.ConsumerLeaderLeasesTbl),
		consumer.WithPollInterval(50*time.Millisecond),
	)
	if err != nil {
		return nil, fmt.Errorf("reception consumer daemon: %w", err)
	}

	// ---- Consultations NATS JetStream Inbound ACL ----
	inboundACL := conssub.NewInboundACL(js, pool, cmdBus, logger)
	inboundACL.OnPatientCalled = hooks.OnPatientCalledACL
	inboundACL.OnPatientErased = hooks.OnPatientErasedACL

	return &App{
		Pool:                pool,
		NATSConn:            nc,
		JS:                  js,
		CommandBus:          cmdBus,
		QueryBus:            qryBus,
		ReceptionDaemon:     recDaemon,
		InboundACL:          inboundACL,
		CachingKeyring:      cachingKR,
		PatientAdapter:      patientAdapter,
		PatientSnapshotRepo: patientSnapRepo,
		Logger:              logger,
	}, nil
}

// Close releases pooled connections.
func (a *App) Close() {
	if a.NATSConn != nil {
		a.NATSConn.Close()
	}
	if a.Pool != nil {
		a.Pool.Close()
	}
}
