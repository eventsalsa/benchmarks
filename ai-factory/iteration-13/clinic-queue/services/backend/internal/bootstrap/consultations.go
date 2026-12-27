package bootstrap

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5"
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

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concqrs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/cqrs"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	conpersistence "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	conproj "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/projections"
	conreactors "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/reactors"
	consubs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/shared/schemaiso"
)

type consultationsStoresOut struct {
	fx.Out
	RawStore      *storepostgres.Store `name:"consultations_raw_store"`
	EventStore    store.EventStore     `name:"consultations_store"`
	SnapshotStore snapshot.Store       `name:"consultations_snap_store"`
	DLQStore      *dlqpostgres.DLQ     `name:"consultations_dlq_store"`
}

func newConsultationsStores() (consultationsStoresOut, error) {
	raw := storepostgres.NewStore(storepostgres.NewStoreConfig(
		storepostgres.WithEventsTable(conpersistence.EventsTable),
		storepostgres.WithStreamHeadsTable(conpersistence.StreamHeadsTable),
	))
	snaps, err := snappostgres.NewStore(snappostgres.NewStoreConfig(
		snappostgres.WithSnapshotsTable(conpersistence.SnapshotsTable),
	))
	if err != nil {
		return consultationsStoresOut{}, fmt.Errorf("init consultations snapshot store: %w", err)
	}
	dlqStore, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable(conpersistence.DLQEntriesTable),
		dlqpostgres.WithArchiveTable(conpersistence.DLQArchiveTable),
	)
	if err != nil {
		return consultationsStoresOut{}, fmt.Errorf("init consultations dlq store: %w", err)
	}
	return consultationsStoresOut{
		RawStore:      raw,
		EventStore:    raw,
		SnapshotStore: snaps,
		DLQStore:      dlqStore,
	}, nil
}

type consultationsKeyStoreOut struct {
	fx.Out
	KeyStore *encpostgres.Store `name:"consultations_key_store"`
}

func newConsultationsKeyStore(crypto *CryptoBundle) consultationsKeyStoreOut {
	ks := encpostgres.NewStore(crypto.Envelope, encpostgres.Config{
		Schema: conpersistence.SchemaName,
		Table:  conpersistence.EncryptionKeysTable,
	})
	return consultationsKeyStoreOut{KeyStore: ks}
}

type consultationsProjParams struct {
	fx.In
	Crypto   *CryptoBundle
	KeyStore *encpostgres.Store `name:"consultations_key_store"`
}

type consultationsProjOut struct {
	fx.Out
	EventCodec      *conpersistence.EventCodec
	PatientProfProj cqrspostgres.Projection `name:"consultations_proj_patient_profiles"`
	SummaryProj     cqrspostgres.Projection `name:"consultations_proj_consultation_summaries"`
}

func newConsultationsProjections(p consultationsProjParams) (consultationsProjOut, error) {
	codec, err := conpersistence.NewEventCodec(p.Crypto.Envelope, p.KeyStore)
	if err != nil {
		return consultationsProjOut{}, err
	}
	return consultationsProjOut{
		EventCodec:      codec,
		PatientProfProj: conproj.NewPatientProfiles(codec, p.Crypto.Envelope, p.KeyStore),
		SummaryProj:     conproj.NewConsultationSummaries(codec, p.Crypto.Envelope, p.KeyStore),
	}, nil
}

type consultationsRegisterParams struct {
	fx.In
	Config          config.ServerConfig
	Pools           *DBPools
	Crypto          *CryptoBundle
	CmdBus          *command.Bus
	QueryBus        *query.Bus
	EventStore      store.EventStore   `name:"consultations_store"`
	SnapshotStore   snapshot.Store     `name:"consultations_snap_store"`
	KeyStore        *encpostgres.Store `name:"consultations_key_store"`
	DLQStore        *dlqpostgres.DLQ   `name:"consultations_dlq_store"`
	EventCodec      *conpersistence.EventCodec
	PatientProfProj cqrspostgres.Projection `name:"consultations_proj_patient_profiles"`
	SummaryProj     cqrspostgres.Projection `name:"consultations_proj_consultation_summaries"`
}

func registerConsultationsCQRS(p consultationsRegisterParams) error {
	rwDB, err := schemaiso.NewRoleScopedPool(p.Pools.AppRW, "consultations_rw")
	if err != nil {
		return err
	}
	roDB, err := schemaiso.NewRoleScopedPool(p.Pools.AppRO, "consultations_ro")
	if err != nil {
		return err
	}

	pSnapPol, err := snapshot.EveryNEvents(int64(p.Config.ConsultationsPatientSnapEvery))
	if err != nil {
		return err
	}
	cSnapPol, err := snapshot.EveryNEvents(int64(p.Config.ConsultationsConsultSnapEvery))
	if err != nil {
		return err
	}

	patientRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  p.EventStore,
		StreamType:  conpersistence.StreamTypePatientRecord,
		Codec:       p.EventCodec,
		Projections: []cqrspostgres.Projection{p.PatientProfProj, &eventTypeFilterProjection{eventType: "PatientDataErased", inner: p.SummaryProj}},
	}
	patientRepo, err := cqrspostgres.NewEventRepository(patientRepoCfg)
	if err != nil {
		return err
	}

	consultRepoCfg := cqrspostgres.EventRepositoryConfig[any]{
		DB:          rwDB,
		EventStore:  p.EventStore,
		StreamType:  conpersistence.StreamTypeConsultation,
		Codec:       p.EventCodec,
		Projections: []cqrspostgres.Projection{p.SummaryProj},
	}
	consultRepo, err := cqrspostgres.NewEventRepository(consultRepoCfg)
	if err != nil {
		return err
	}
	consultSnapCodec := conpersistence.NewConsultationSnapshotCodec(p.Crypto.Envelope, p.KeyStore)
	consultAdapter, err := cqrspostgres.NewSnapshotAdapter(cqrspostgres.SnapshotAdapterConfig[domain.Consultation, any]{
		Decider:         persistence.Decider[domain.Consultation, any]{Initial: domain.InitialConsultation, Evolve: domain.EvolveConsultation},
		EventRepository: consultRepoCfg,
		Snapshot: cqrspostgres.SnapshotConfig[domain.Consultation]{
			Store:                  p.SnapshotStore,
			Codec:                  consultSnapCodec,
			Policy:                 cSnapPol,
			SchemaVersion:          conpersistence.SnapshotSchemaVersion,
			BestEffortSnapshotSave: false,
		},
	})
	if err != nil {
		return err
	}

	recordProfile := concqrs.NewRecordPatientProfileHandler(
		rwDB, patientRepo, p.KeyStore, p.SnapshotStore,
		conpersistence.NewPatientRecordSnapshotCodec(p.Crypto.Envelope, p.KeyStore), pSnapPol,
	)
	eraseData := concqrs.NewErasePatientDataHandler(
		rwDB, patientRepo, p.KeyStore, p.SnapshotStore, p.DLQStore, p.Crypto.CachingRing,
	)
	openConsult, err := concqrs.NewOpenConsultationHandler(consultAdapter)
	if err != nil {
		return err
	}
	abortConsult, err := concqrs.NewAbortConsultationHandler(consultAdapter)
	if err != nil {
		return err
	}
	startConsult, err := concqrs.NewStartConsultationHandler(consultAdapter)
	if err != nil {
		return err
	}
	notesHandler := concqrs.NewRecordConsultationNotesHandler(
		rwDB, consultRepo, p.KeyStore, p.SnapshotStore, consultSnapCodec, cSnapPol,
	)
	completeConsult, err := concqrs.NewCompleteConsultationHandler(consultAdapter)
	if err != nil {
		return err
	}
	completeConsultV2, err := concqrs.NewCompleteConsultationV2Handler(consultAdapter)
	if err != nil {
		return err
	}

	regs := []error{
		command.Register(p.CmdBus, commandHandlerFunc(recordProfile.Handle)),
		command.Register(p.CmdBus, commandHandlerFunc(eraseData.Handle)),
		command.Register(p.CmdBus, openConsult),
		command.Register(p.CmdBus, abortConsult),
		command.Register(p.CmdBus, startConsult),
		command.Register(p.CmdBus, commandHandlerFunc(notesHandler.Handle)),
		command.Register(p.CmdBus, completeConsult),
		command.Register(p.CmdBus, completeConsultV2),
	}
	for _, rErr := range regs {
		if rErr != nil {
			return fmt.Errorf("register consultations command: %w", rErr)
		}
	}

	qh := concqrs.NewQueryHandlers(roDB, p.Crypto.Envelope, p.KeyStore)
	qRegs := []error{
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetPatientProfile)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetConsultation)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.ListConsultations)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.GetConsultationV2)),
		query.Register(p.QueryBus, queryHandlerFunc(qh.ListConsultationsV2)),
	}
	for _, rErr := range qRegs {
		if rErr != nil {
			return fmt.Errorf("register consultations query: %w", rErr)
		}
	}
	return nil
}

func newConsultationsOutboundPublisher(pub message.Publisher) conmsg.OutboundPublisher {
	return conmsg.NewWatermillOutboundPublisher(pub)
}

type consultationsWorkerParams struct {
	fx.In
	Config    config.ServerConfig
	Pools     *DBPools
	Crypto    *CryptoBundle
	CmdBus    *command.Bus
	RawStore  *storepostgres.Store `name:"consultations_raw_store"`
	DLQStore  *dlqpostgres.DLQ     `name:"consultations_dlq_store"`
	Codec     *conpersistence.EventCodec
	OutPub    conmsg.OutboundPublisher
	WMLogger  watermill.LoggerAdapter
	Publisher message.Publisher
}

type consultationsWorkerOut struct {
	fx.Out
	Daemon *consumer.Daemon `name:"consultations_daemon"`
	Router *message.Router  `name:"consultations_router"`
}

func newConsultationsWorkers(p consultationsWorkerParams) (consultationsWorkerOut, error) {
	poison := conreactors.NewConsumerPoisonHandler(p.Pools.ConsultationsWorker, p.DLQStore, defaultMaxBrokerRetries)
	registry := consumer.NewRegistry()

	relay := conreactors.NewOutboundRelay(p.Pools.ConsultationsWorker, p.Codec, p.OutPub)
	if err := registry.Add(
		relay,
		consumer.OnEventTypes("ConsultationCompleted"),
		consumer.WithStartFromHead(),
		consumer.WithMaxRetries(defaultMaxBrokerRetries),
		consumer.WithPoisonHandler(poison),
	); err != nil {
		return consultationsWorkerOut{}, fmt.Errorf("register consultations outbound relay: %w", err)
	}

	daemon, err := consumer.New(
		p.Pools.ConsultationsWorker,
		p.RawStore,
		registry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(conpersistence.InstancesTable),
		consumer.WithAssignmentsTable(conpersistence.AssignmentsTable),
		consumer.WithCheckpointsTable(conpersistence.CheckpointsTable),
		consumer.WithLeaderLeasesTable(conpersistence.LeaderLeasesTable),
		consumer.WithBatchSize(defaultDaemonBatchSize),
		consumer.WithPollInterval(defaultDaemonPollInterval),
		consumer.WithMaxPollInterval(defaultDaemonMaxPoll),
		consumer.WithHeartbeatInterval(defaultHeartbeatInterval),
		consumer.WithHeartbeatTimeout(defaultHeartbeatTimeout),
		consumer.WithRebalanceInterval(defaultRebalanceInterval),
		consumer.WithShutdownTimeout(defaultShutdownTimeout),
	)
	if err != nil {
		return consultationsWorkerOut{}, fmt.Errorf("init consultations daemon: %w", err)
	}

	router, err := message.NewRouter(message.RouterConfig{}, p.WMLogger)
	if err != nil {
		return consultationsWorkerOut{}, fmt.Errorf("init consultations router: %w", err)
	}
	retryMW := newRetryMiddleware()

	type subSpec struct {
		name    string
		topic   string
		handler message.NoPublishHandlerFunc
	}
	specs := []subSpec{
		{
			name:    "consultations_patient_registered",
			topic:   recpublic.TopicPatientRegistered,
			handler: conmsgNoPub(consubs.NewPatientRegisteredSubscriber(p.CmdBus, p.Crypto.Envelope).Handle),
		},
		{
			name:    "consultations_patient_erased",
			topic:   recpublic.TopicPatientErased,
			handler: conmsgNoPub(consubs.NewPatientErasedSubscriber(p.CmdBus).Handle),
		},
		{
			name:    "consultations_queue_entry_called",
			topic:   recpublic.TopicQueueEntryCalled,
			handler: conmsgNoPub(consubs.NewQueueEntryCalledSubscriber(p.CmdBus).Handle),
		},
		{
			name:    "consultations_queue_entry_called_v2",
			topic:   recpublic.TopicQueueEntryCalledV2,
			handler: conmsgNoPub(consubs.NewQueueEntryCalledV2Subscriber(p.CmdBus).Handle),
		},
		{
			name:    "consultations_queue_entry_closed",
			topic:   recpublic.TopicQueueEntryClosed,
			handler: conmsgNoPub(consubs.NewQueueEntryClosedSubscriber(p.CmdBus).Handle),
		},
	}
	for _, sp := range specs {
		sub, err := newNATSSubscriber(p.Config.NATSURL.Value(), sp.name, p.WMLogger)
		if err != nil {
			return consultationsWorkerOut{}, fmt.Errorf("init subscriber %s: %w", sp.name, err)
		}
		dlqMW := conmsg.NewWatermillDLQMiddleware(
			p.Pools.ConsultationsWorker, p.DLQStore,
			sp.name, sp.topic, defaultMaxBrokerRetries, failure.IsPermanent,
		)
		h := router.AddConsumerHandler(sp.name, sp.topic, sub, sp.handler)
		h.AddMiddleware(dlqMW, retryMW.Middleware, middleware.Recoverer)
	}
	return consultationsWorkerOut{Daemon: daemon, Router: router}, nil
}

func conmsgNoPub(fn func(*message.Message) ([]*message.Message, error)) message.NoPublishHandlerFunc {
	return func(msg *message.Message) error {
		_, err := fn(msg)
		return err
	}
}

type eventTypeFilterProjection struct {
	eventType string
	inner     cqrspostgres.Projection
}

func (f *eventTypeFilterProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	if pe.EventType != f.eventType {
		return nil
	}
	return f.inner.Handle(ctx, tx, pe)
}
