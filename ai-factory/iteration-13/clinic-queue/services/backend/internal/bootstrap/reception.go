package bootstrap

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	reccqrs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/cqrs"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	recpersistence "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recproj "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/projections"
	recreactors "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/reactors"
	recsubs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/shared/schemaiso"
)

const (
	defaultDaemonBatchSize    = 50
	defaultDaemonPollInterval = 100 * time.Millisecond
	defaultDaemonMaxPoll      = 500 * time.Millisecond
	defaultHeartbeatInterval  = 250 * time.Millisecond
	defaultHeartbeatTimeout   = 5 * time.Second
	defaultRebalanceInterval  = 100 * time.Millisecond
	defaultShutdownTimeout    = 5 * time.Second
)

// ReceptionDeps carries wired reception infrastructure for runtime supervision and tests.
type ReceptionDeps struct {
	RawStore       *storepostgres.Store
	EventStore     store.EventStore
	SnapshotStore  snapshot.Store
	KeyStore       *encpostgres.Store
	DLQStore       *dlqpostgres.DLQ
	EventCodec     *recpersistence.EventCodec
	Daemon         *consumer.Daemon
	Router         *message.Router
	WorkerPool     *pgxpool.Pool
	OutboundPub    recmsg.OutboundPublisher
	PatientDirProj cqrspostgres.Projection
	QueueBoardProj cqrspostgres.Projection
	KioskCredProj  cqrspostgres.Projection
}

type receptionStoresOut struct {
	fx.Out
	RawStore      *storepostgres.Store `name:"reception_raw_store"`
	EventStore    store.EventStore     `name:"reception_store"`
	SnapshotStore snapshot.Store       `name:"reception_snap_store"`
	DLQStore      *dlqpostgres.DLQ     `name:"reception_dlq_store"`
}

func newReceptionStores() (receptionStoresOut, error) {
	raw := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(recpersistence.EventsTable),
		storepostgres.WithStreamHeadsTable(recpersistence.StreamHeadsTable),
	))
	snaps, err := snappostgres.NewStore(snappostgres.NewStoreConfig(
		snappostgres.WithSnapshotsTable(recpersistence.SnapshotsTable),
	))
	if err != nil {
		return receptionStoresOut{}, fmt.Errorf("init reception snapshot store: %w", err)
	}
	dlqStore, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable(recpersistence.DLQEntriesTable),
		dlqpostgres.WithArchiveTable(recpersistence.DLQArchiveTable),
	)
	if err != nil {
		return receptionStoresOut{}, fmt.Errorf("init reception dlq store: %w", err)
	}
	return receptionStoresOut{
		RawStore:      raw,
		EventStore:    raw,
		SnapshotStore: snaps,
		DLQStore:      dlqStore,
	}, nil
}

type receptionKeyStoreParams struct {
	fx.In
	Crypto *CryptoBundle
}

type receptionKeyStoreOut struct {
	fx.Out
	KeyStore *encpostgres.Store `name:"reception_key_store"`
}

func newReceptionKeyStore(p receptionKeyStoreParams) receptionKeyStoreOut {
	ks := encpostgres.NewStore(p.Crypto.Envelope, encpostgres.Config{
		Schema: recpersistence.SchemaName,
		Table:  recpersistence.EncryptionKeysTable,
	})
	return receptionKeyStoreOut{KeyStore: ks}
}

type receptionProjParams struct {
	fx.In
	Crypto   *CryptoBundle
	KeyStore *encpostgres.Store `name:"reception_key_store"`
}

type receptionProjOut struct {
	fx.Out
	EventCodec     *recpersistence.EventCodec
	PatientDirProj cqrspostgres.Projection `name:"reception_proj_patient_directory"`
	QueueBoardProj cqrspostgres.Projection `name:"reception_proj_queue_board"`
	KioskCredProj  cqrspostgres.Projection `name:"reception_proj_kiosk_credentials"`
}

func newReceptionProjections(p receptionProjParams) (receptionProjOut, error) {
	codec, err := recpersistence.NewEventCodec(p.Crypto.Envelope, p.KeyStore)
	if err != nil {
		return receptionProjOut{}, err
	}
	return receptionProjOut{
		EventCodec:     codec,
		PatientDirProj: recproj.NewPatientDirectory(codec, p.Crypto.Envelope, p.KeyStore, p.Crypto.EmailHasher),
		QueueBoardProj: recproj.NewQueueBoard(codec),
		KioskCredProj:  recproj.NewKioskCredentials(codec),
	}, nil
}

type receptionRegisterParams struct {
	fx.In
	Config         config.ServerConfig
	Pools          *DBPools
	Crypto         *CryptoBundle
	CmdBus         *command.Bus
	QueryBus       *query.Bus
	EventStore     store.EventStore   `name:"reception_store"`
	SnapshotStore  snapshot.Store     `name:"reception_snap_store"`
	KeyStore       *encpostgres.Store `name:"reception_key_store"`
	DLQStore       *dlqpostgres.DLQ   `name:"reception_dlq_store"`
	EventCodec     *recpersistence.EventCodec
	PatientDirProj cqrspostgres.Projection `name:"reception_proj_patient_directory"`
	QueueBoardProj cqrspostgres.Projection `name:"reception_proj_queue_board"`
	KioskCredProj  cqrspostgres.Projection `name:"reception_proj_kiosk_credentials"`
}

func registerReceptionCQRS(p receptionRegisterParams) error {
	rwDB, err := schemaiso.NewRoleScopedPool(p.Pools.AppRW, "reception_rw")
	if err != nil {
		return err
	}
	roDB, err := schemaiso.NewRoleScopedPool(p.Pools.AppRO, "reception_ro")
	if err != nil {
		return err
	}

	pSnapPol, err := snapshot.EveryNEvents(int64(p.Config.ReceptionPatientSnapshotEvery))
	if err != nil {
		return err
	}
	qSnapPol, err := snapshot.EveryNEvents(int64(p.Config.ReceptionQueueSnapshotEvery))
	if err != nil {
		return err
	}
	cSnapPol, err := snapshot.EveryNEvents(int64(p.Config.ReceptionCredentialSnapEvery))
	if err != nil {
		return err
	}

	patientRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  p.EventStore,
		StreamType:  recpersistence.StreamTypePatient,
		Codec:       p.EventCodec,
		Projections: []cqrspostgres.Projection{p.PatientDirProj},
	}
	patientRepo, err := cqrspostgres.NewEventRepository(patientRepoCfg)
	if err != nil {
		return err
	}

	queueRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  p.EventStore,
		StreamType:  recpersistence.StreamTypeClinicQueue,
		Codec:       p.EventCodec,
		Projections: []cqrspostgres.Projection{p.QueueBoardProj},
	}
	queueRepo, err := cqrspostgres.NewEventRepository(queueRepoCfg)
	if err != nil {
		return err
	}
	queueAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.ClinicQueue, any]{
		Decider:         persistence.Decider[domain.ClinicQueue, any]{Initial: domain.InitialClinicQueue, Evolve: domain.EvolveClinicQueue},
		EventRepository: queueRepoCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.ClinicQueue]{
			Store:                  p.SnapshotStore,
			Codec:                  recpersistence.NewClinicQueueSnapshotCodec(),
			Policy:                 qSnapPol,
			SchemaVersion:          recpersistence.SnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return err
	}

	credRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  p.EventStore,
		StreamType:  recpersistence.StreamTypeKioskCredential,
		Codec:       p.EventCodec,
		Projections: []cqrspostgres.Projection{p.KioskCredProj},
	}
	credRepo, err := cqrspostgres.NewEventRepository(credRepoCfg)
	if err != nil {
		return err
	}
	credAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.KioskCredential, any]{
		Decider:         persistence.Decider[domain.KioskCredential, any]{Initial: domain.InitialKioskCredential, Evolve: domain.EvolveKioskCredential},
		EventRepository: credRepoCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.KioskCredential]{
			Store:                  p.SnapshotStore,
			Codec:                  recpersistence.NewKioskCredentialSnapshotCodec(),
			Policy:                 cSnapPol,
			SchemaVersion:          recpersistence.SnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return err
	}

	regHandler := reccqrs.NewRegisterPatientHandler(
		rwDB, patientRepo, p.KeyStore, p.Crypto.EmailHasher,
		p.SnapshotStore, recpersistence.NewPatientSnapshotCodec(p.Crypto.Envelope, p.KeyStore), pSnapPol,
	)
	eraseHandler := reccqrs.NewErasePatientHandler(
		rwDB, patientRepo, p.KeyStore, p.SnapshotStore, p.DLQStore, p.Crypto.CachingRing,
	)
	checkInHandler := reccqrs.NewCheckInPatientHandler(
		rwDB, queueRepo, p.SnapshotStore, recpersistence.NewClinicQueueSnapshotCodec(), qSnapPol,
	)
	escalateHandler, err := reccqrs.NewEscalateQueueEntryPriorityHandler(queueAdapter)
	if err != nil {
		return err
	}
	callNextHandler, err := reccqrs.NewCallNextPatientHandler(queueAdapter)
	if err != nil {
		return err
	}
	cancelHandler, err := reccqrs.NewCancelQueueEntryHandler(queueAdapter)
	if err != nil {
		return err
	}
	noShowHandler, err := reccqrs.NewRecordNoShowHandler(queueAdapter)
	if err != nil {
		return err
	}
	completeHandler, err := reccqrs.NewCompleteQueueEntryHandler(queueAdapter)
	if err != nil {
		return err
	}
	issueCredHandler := reccqrs.NewIssueKioskCredentialHandler(
		rwDB, credRepo, p.Crypto.KioskHasher, p.SnapshotStore, recpersistence.NewKioskCredentialSnapshotCodec(), cSnapPol,
	)
	verifyCredHandler, err := reccqrs.NewVerifyKioskCredentialHandler(credAdapter, p.Crypto.KioskHasher)
	if err != nil {
		return err
	}
	revokeCredHandler, err := reccqrs.NewRevokeKioskCredentialHandler(credAdapter)
	if err != nil {
		return err
	}
	revokeCredPolicyHandler, err := reccqrs.NewRevokeKioskCredentialPolicyHandler(credAdapter)
	if err != nil {
		return err
	}

	registrations := []error{
		command.Register(p.CmdBus, commandHandlerFunc(regHandler.Handle)),
		command.Register(p.CmdBus, commandHandlerFunc(eraseHandler.Handle)),
		command.Register(p.CmdBus, commandHandlerFunc(checkInHandler.Handle)),
		command.Register(p.CmdBus, commandHandlerFunc(checkInHandler.HandleV2)),
		command.Register(p.CmdBus, escalateHandler),
		command.Register(p.CmdBus, callNextHandler),
		command.Register(p.CmdBus, cancelHandler),
		command.Register(p.CmdBus, noShowHandler),
		command.Register(p.CmdBus, completeHandler),
		command.Register(p.CmdBus, commandHandlerFunc(issueCredHandler.Handle)),
		command.Register(p.CmdBus, verifyCredHandler),
		command.Register(p.CmdBus, revokeCredHandler),
		command.Register(p.CmdBus, revokeCredPolicyHandler),
	}
	for _, rErr := range registrations {
		if rErr != nil {
			return fmt.Errorf("register reception command: %w", rErr)
		}
	}

	qh := reccqrs.NewQueryHandlers(roDB, p.Crypto.Envelope, p.KeyStore)
	qRegs := []error{
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetPatient)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.ListQueueBoard)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetQueueEntry)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.ListQueueBoardV2)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetQueueEntryV2)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.ListKioskCredentials)),
	}
	for _, rErr := range qRegs {
		if rErr != nil {
			return fmt.Errorf("register reception query: %w", rErr)
		}
	}
	return nil
}

type receptionWorkerParams struct {
	fx.In
	Config    config.ServerConfig
	Pools     *DBPools
	Crypto    *CryptoBundle
	CmdBus    *command.Bus
	RawStore  *storepostgres.Store `name:"reception_raw_store"`
	KeyStore  *encpostgres.Store   `name:"reception_key_store"`
	DLQStore  *dlqpostgres.DLQ     `name:"reception_dlq_store"`
	Codec     *recpersistence.EventCodec
	OutPub    recmsg.OutboundPublisher
	WMLogger  watermill.LoggerAdapter
	Publisher message.Publisher
}

type receptionWorkerOut struct {
	fx.Out
	Daemon *consumer.Daemon `name:"reception_daemon"`
	Router *message.Router  `name:"reception_router"`
}

func newReceptionOutboundPublisher(pub message.Publisher, crypto *CryptoBundle) recmsg.OutboundPublisher {
	return recmsg.NewWatermillOutboundPublisher(pub, crypto.Envelope)
}

func newReceptionWorkers(p receptionWorkerParams) (receptionWorkerOut, error) {
	poison := recreactors.NewConsumerPoisonHandler(p.Pools.ReceptionWorker, p.DLQStore, defaultMaxBrokerRetries)
	registry := consumer.NewRegistry()

	relay := recreactors.NewOutboundRelay(p.Pools.ReceptionWorker, p.Codec, p.KeyStore, p.OutPub)
	if err := registry.Add(
		relay,
		consumer.OnEventTypes(
			"PatientRegistered", "PatientErased",
			"QueueEntryCalled", "QueueEntryCancelled", "QueueEntryMarkedNoShow",
		),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(defaultMaxBrokerRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return receptionWorkerOut{}, fmt.Errorf("register reception outbound relay: %w", err)
	}

	lockout := recreactors.NewKioskLockoutPolicy(p.Pools.ReceptionWorker, p.Codec, p.CmdBus)
	if err := registry.Add(
		lockout,
		consumer.OnEventTypes("KioskCredentialVerificationFailed"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(defaultMaxBrokerRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return receptionWorkerOut{}, fmt.Errorf("register lockout policy: %w", err)
	}

	erasurePol := recreactors.NewKioskErasurePolicy(p.Pools.ReceptionWorker, p.Codec, p.CmdBus)
	if err := registry.Add(
		erasurePol,
		consumer.OnEventTypes("PatientErased"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(defaultMaxBrokerRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return receptionWorkerOut{}, fmt.Errorf("register erasure policy: %w", err)
	}

	daemon, err := consumer.New(
		p.Pools.ReceptionWorker,
		p.RawStore,
		registry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(recpersistence.InstancesTable),
		consumer.WithAssignmentsTable(recpersistence.AssignmentsTable),
		consumer.WithCheckpointsTable(recpersistence.CheckpointsTable),
		consumer.WithLeaderLeasesTable(recpersistence.LeaderLeasesTable),
		consumer.WithBatchSize(defaultDaemonBatchSize),
		consumer.WithPollInterval(defaultDaemonPollInterval),
		consumer.WithMaxPollInterval(defaultDaemonMaxPoll),
		consumer.WithHeartbeatInterval(defaultHeartbeatInterval),
		consumer.WithHeartbeatTimeout(defaultHeartbeatTimeout),
		consumer.WithRebalanceInterval(defaultRebalanceInterval),
		consumer.WithShutdownTimeout(defaultShutdownTimeout),
	)
	if err != nil {
		return receptionWorkerOut{}, fmt.Errorf("init reception daemon: %w", err)
	}

	router, err := message.NewRouter(message.RouterConfig{}, p.WMLogger)
	if err != nil {
		return receptionWorkerOut{}, fmt.Errorf("init reception router: %w", err)
	}
	retryMW := newRetryMiddleware()

	type recSubSpec struct {
		name    string
		topic   string
		handler message.NoPublishHandlerFunc
	}
	recSpecs := []recSubSpec{
		{
			name:    "reception_consultation_completed",
			topic:   conpublic.TopicConsultationCompleted,
			handler: recmsgNoPub(recsubs.NewConsultationCompletedSubscriber(p.CmdBus).Handle),
		},
		{
			name:    "reception_consultation_completed_v2",
			topic:   conpublic.TopicConsultationCompletedV2,
			handler: recmsgNoPub(recsubs.NewConsultationCompletedV2Subscriber(p.CmdBus).Handle),
		},
	}
	for _, sp := range recSpecs {
		sub, err := newNATSSubscriber(p.Config.NATSURL.Value(), sp.name, p.WMLogger)
		if err != nil {
			return receptionWorkerOut{}, fmt.Errorf("init reception nats subscriber %s: %w", sp.name, err)
		}
		dlqMW := recmsg.NewWatermillDLQMiddleware(
			p.Pools.ReceptionWorker, p.DLQStore,
			sp.name, sp.topic, defaultMaxBrokerRetries, failure.IsPermanent,
		)
		h := router.AddConsumerHandler(sp.name, sp.topic, sub, sp.handler)
		h.AddMiddleware(dlqMW, retryMW.Middleware, middleware.Recoverer)
	}

	return receptionWorkerOut{Daemon: daemon, Router: router}, nil
}

func recmsgNoPub(fn func(*message.Message) ([]*message.Message, error)) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		_, err := fn(msg)
		return err
	}
}
