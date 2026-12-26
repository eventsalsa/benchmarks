package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"uuid"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"
	encpostgres "eventsalsa.dev/encryption/postgres"
	snappostgres "eventsalsa.dev/snapshot/postgres"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/ThreeDotsLabs/watermill"
	wmNats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"

	consultationCQRS "github.com/clinic-queue/backend/internal/component/consultation/infra/cqrs"
	consultationPersist "github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
	consultationProj "github.com/clinic-queue/backend/internal/component/consultation/infra/projections"
	consultationReactors "github.com/clinic-queue/backend/internal/component/consultation/infra/reactors"
	consultationSubs "github.com/clinic-queue/backend/internal/component/consultation/infra/subscribers"
	consultationEvents "github.com/clinic-queue/backend/internal/component/consultation/public/events"
	receptionCQRS "github.com/clinic-queue/backend/internal/component/reception/infra/cqrs"
	receptionPersist "github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
	receptionProj "github.com/clinic-queue/backend/internal/component/reception/infra/projections"
	receptionReactors "github.com/clinic-queue/backend/internal/component/reception/infra/reactors"
	receptionSubs "github.com/clinic-queue/backend/internal/component/reception/infra/subscribers"
	receptionPub "github.com/clinic-queue/backend/internal/component/reception/public"
	receptionEvents "github.com/clinic-queue/backend/internal/component/reception/public/events"
	"github.com/clinic-queue/backend/internal/delivery/http/rest"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
	"github.com/clinic-queue/backend/migrations"
)

// App holds the wired clinic reception and consultation backend runtime.
type App struct {
	HTTPServer         *http.Server
	Pool               *pgxpool.Pool
	ReceptionDaemon    *consumer.Daemon
	ConsultationDaemon *consumer.Daemon
	Router             *message.Router
	Publisher          message.Publisher
	ReceptionSub       message.Subscriber
	ConsultationSub    message.Subscriber
	Logger             *slog.Logger
}

func newCachingEnv(kekID string, rawKey []byte, ttl time.Duration) (*envelope.Envelope, *kek.CachingKeyring, error) {
	kr, err := local.NewKeyringFromMap(map[string][]byte{kekID: rawKey}, kekID)
	if err != nil {
		return nil, nil, err
	}
	ckr, err := kek.NewCachingKeyring(kr, kek.CacheConfig{
		TTL:        ttl,
		MaxEntries: 1024,
	})
	if err != nil {
		return nil, nil, err
	}
	return envelope.New(ckr, aesgcm.New()), ckr, nil
}

// New builds and wires the complete backend stack (migrations, DB pool, encryption, CQRS buses, NATS JetStream, daemons, REST server).
func New(ctx context.Context, cfg Config, logger *slog.Logger) (*App, error) {
	if logger == nil {
		logger = slog.Default()
	}

	if err := migrations.Apply(ctx, cfg.DatabaseURL); err != nil {
		return nil, fmt.Errorf("bootstrap: apply migrations: %w", err)
	}

	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: parse database url: %w", err)
	}
	poolCfg.MaxConns = 20
	poolCfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: connect postgres: %w", err)
	}

	recKEK, err := DecodeKey32("CLINIC_RECEPTION_KEK", cfg.ReceptionKEKB64)
	if err != nil {
		return nil, err
	}
	conKEK, err := DecodeKey32("CLINIC_CONSULTATION_KEK", cfg.ConsultationKEKB64)
	if err != nil {
		return nil, err
	}
	transitKEK, err := DecodeKey32("CLINIC_TRANSIT_KEK", cfg.TransitKEKB64)
	if err != nil {
		return nil, err
	}
	hmacKey, err := DecodeKey32("CLINIC_HMAC_KEY", cfg.HMACKeyB64)
	if err != nil {
		return nil, err
	}

	recEnv, recCKR, err := newCachingEnv("reception-v1", recKEK, 2*time.Second)
	if err != nil {
		return nil, err
	}
	conEnv, conCKR, err := newCachingEnv("consultation-v1", conKEK, 2*time.Second)
	if err != nil {
		return nil, err
	}
	transitEnv, _, err := newCachingEnv("transit-v1", transitKEK, 30*time.Second)
	if err != nil {
		return nil, err
	}
	hasher, err := hash.NewHMACHasher(hmacKey)
	if err != nil {
		return nil, err
	}

	recKeyStore := encpostgres.NewStore(recEnv, encpostgres.Config{
		Schema: receptionPersist.Schema,
		Table:  receptionPersist.EncryptionKeysTable,
	})
	conKeyStore := encpostgres.NewStore(conEnv, encpostgres.Config{
		Schema: consultationPersist.Schema,
		Table:  consultationPersist.EncryptionKeysTable,
	})

	recCrypto := &receptionPersist.CryptoDeps{Env: recEnv, KeyStore: recKeyStore, Hasher: hasher}
	conCrypto := &consultationPersist.CryptoDeps{Env: conEnv, KeyStore: conKeyStore}

	recFieldCodec, err := receptionPersist.NewFieldCodec()
	if err != nil {
		return nil, err
	}
	conFieldCodec, err := consultationPersist.NewFieldCodec()
	if err != nil {
		return nil, err
	}

	recStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      receptionPersist.EventsTable,
		StreamHeadsTable: receptionPersist.StreamHeadsTable,
	})
	conStore := storepostgres.NewStore(&storepostgres.StoreConfig{
		EventsTable:      consultationPersist.EventsTable,
		StreamHeadsTable: consultationPersist.StreamHeadsTable,
	})

	recSnapStore, err := snappostgres.NewStore(&snappostgres.StoreConfig{
		SnapshotsTable: receptionPersist.SnapshotsTable,
	})
	if err != nil {
		return nil, err
	}
	conSnapStore, err := snappostgres.NewStore(&snappostgres.StoreConfig{
		SnapshotsTable: consultationPersist.SnapshotsTable,
	})
	if err != nil {
		return nil, err
	}

	recCodec := receptionPersist.NewBatchEventCodec(recCrypto, recFieldCodec)
	conCodec := consultationPersist.NewBatchEventCodec(conCrypto, conFieldCodec)

	patientRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		StreamType:  receptionPersist.StreamTypePatient,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.PatientDirectoryProjection(recCrypto, recFieldCodec)},
	})
	if err != nil {
		return nil, err
	}
	queueEntryRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		StreamType:  receptionPersist.StreamTypeQueueEntry,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.QueueBoardProjection(recCrypto, recFieldCodec)},
	})
	if err != nil {
		return nil, err
	}
	kioskCredRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		StreamType:  receptionPersist.StreamTypeKioskCredential,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.KioskCredentialsProjection(recCrypto, recFieldCodec)},
	})
	if err != nil {
		return nil, err
	}
	followUpRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  recStore,
		StreamType:  receptionPersist.StreamTypeFollowUp,
		Codec:       recCodec,
		Projections: []cqrspostgres.Projection{receptionProj.FollowUpsProjection(recCrypto, recFieldCodec)},
	})
	if err != nil {
		return nil, err
	}
	consultationRepo, err := cqrspostgres.NewEventRepository(cqrspostgres.EventRepositoryConfig[any]{
		DB:          pool,
		EventStore:  conStore,
		StreamType:  consultationPersist.StreamTypeConsultation,
		Codec:       conCodec,
		Projections: []cqrspostgres.Projection{consultationProj.ConsultationRecordsProjection(conCrypto, conFieldCodec)},
	})
	if err != nil {
		return nil, err
	}

	// Command & Query buses with canonical middleware ordering.
	cmdObsMW, err := command.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	isTransientOCC := func(err error) bool {
		return err != nil && (cqrspostgres.IsConcurrencyConflict(err) ||
			errors.Is(err, encryption.ErrKeyConflict) ||
			strings.Contains(err.Error(), "changed concurrently"))
	}
	cmdRetryMW, err := command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		RetryIf:     isTransientOCC,
	})
	if err != nil {
		return nil, err
	}
	// Convert exhausted OCC conflicts into a rejected 409 sentinel strictly AFTER retries finish.
	occExhaustedMW := func(next command.UntypedFunc) command.UntypedFunc {
		return func(ctx context.Context, cmd any) error {
			err := next(ctx, cmd)
			if isTransientOCC(err) {
				return command.Reject(receptionPub.ErrInvalidStateTransition)
			}
			return err
		}
	}
	cmdBus, err := command.NewBus(
		command.WithErrorClassifier(func(err error) error {
			err = receptionCQRS.ClassifyError(err)
			if command.IsRejected(err) {
				return err
			}
			return consultationCQRS.ClassifyError(err)
		}),
		command.WithMiddleware(
			cmdObsMW,
			command.DisallowNestedCommandMiddleware(),
			occExhaustedMW,
			cmdRetryMW,
		),
	)
	if err != nil {
		return nil, err
	}
	if err := receptionCQRS.RegisterPatientCommands(cmdBus, receptionCQRS.HandlerDeps{
		Pool:           pool,
		PatientRepo:    patientRepo,
		QueueEntryRepo: queueEntryRepo,
		KioskCredRepo:  kioskCredRepo,
		FollowUpRepo:   followUpRepo,
		SnapshotStore:  recSnapStore,
		Crypto:         recCrypto,
		CachingKeyring: recCKR,
	}); err != nil {
		return nil, err
	}
	if err := consultationCQRS.RegisterConsultationCommands(cmdBus, consultationCQRS.HandlerDeps{
		Pool:             pool,
		ConsultationRepo: consultationRepo,
		SnapshotStore:    conSnapStore,
		Crypto:           conCrypto,
		CachingKeyring:   conCKR,
	}); err != nil {
		return nil, err
	}

	qObsMW, err := query.ObservabilityMiddleware()
	if err != nil {
		return nil, err
	}
	queryBus, err := query.NewBus(
		query.WithMiddleware(
			qObsMW,
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		return nil, err
	}
	if err := receptionCQRS.RegisterPatientQueries(queryBus, pool, recCrypto); err != nil {
		return nil, err
	}
	if err := receptionCQRS.RegisterFollowUpQueries(queryBus, pool, recCrypto); err != nil {
		return nil, err
	}
	if err := consultationCQRS.RegisterConsultationQueries(queryBus, pool, conCrypto); err != nil {
		return nil, err
	}

	// Ensure wildcard JetStream streams cover our integration topics before Watermill connects.
	if err := ensureJetStreamStreams(cfg.NATSURL); err != nil {
		return nil, fmt.Errorf("bootstrap: ensure jetstream streams: %w", err)
	}

	// NATS JetStream publisher & subscribers (AutoProvision disabled because ensureJetStreamStreams owns stream topology).
	wmLogger := watermill.NewSlogLogger(logger)
	marshaler := &wmNats.NATSMarshaler{}
	jsCfg := wmNats.JetStreamConfig{
		Disabled:      false,
		AutoProvision: false,
		AckAsync:      false,
		TrackMsgID:    true,
		DurablePrefix: "clinic",
	}

	publisher, err := wmNats.NewPublisher(wmNats.PublisherConfig{
		URL:         cfg.NATSURL,
		Marshaler:   marshaler,
		JetStream:   jsCfg,
		NatsOptions: []nats.Option{nats.Timeout(10 * time.Second), nats.RetryOnFailedConnect(true), nats.MaxReconnects(10), nats.ReconnectWait(500 * time.Millisecond)},
	}, wmLogger)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: nats publisher: %w", err)
	}

	durableCalc := func(prefix, topic string) string {
		return prefix + "_" + strings.ReplaceAll(topic, ".", "_")
	}

	recSubCfg := wmNats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "reception",
		Unmarshaler:      marshaler,
		JetStream: wmNats.JetStreamConfig{
			Disabled:          false,
			AutoProvision:     false,
			AckAsync:          false,
			TrackMsgID:        true,
			DurablePrefix:     "reception",
			DurableCalculator: durableCalc,
		},
		NatsOptions:      []nats.Option{nats.Timeout(10 * time.Second), nats.RetryOnFailedConnect(true), nats.MaxReconnects(10), nats.ReconnectWait(500 * time.Millisecond)},
		AckWaitTimeout:   10 * time.Second,
		SubscribersCount: 1,
	}
	recSub, err := wmNats.NewSubscriber(recSubCfg, wmLogger)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: reception nats subscriber: %w", err)
	}

	conSubCfg := wmNats.SubscriberConfig{
		URL:              cfg.NATSURL,
		QueueGroupPrefix: "consultation",
		Unmarshaler:      marshaler,
		JetStream: wmNats.JetStreamConfig{
			Disabled:          false,
			AutoProvision:     false,
			AckAsync:          false,
			TrackMsgID:        true,
			DurablePrefix:     "consultation",
			DurableCalculator: durableCalc,
		},
		NatsOptions:      []nats.Option{nats.Timeout(10 * time.Second), nats.RetryOnFailedConnect(true), nats.MaxReconnects(10), nats.ReconnectWait(500 * time.Millisecond)},
		AckWaitTimeout:   10 * time.Second,
		SubscribersCount: 1,
	}
	conSub, err := wmNats.NewSubscriber(conSubCfg, wmLogger)
	if err != nil {
		return nil, fmt.Errorf("bootstrap: consultation nats subscriber: %w", err)
	}

	// Watermill Router with per-handler middleware: Poison -> Retry -> Recoverer -> Handler.
	router, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, err
	}

	shouldRetry := func(err error) bool {
		if err == nil ||
			errors.Is(err, context.Canceled) ||
			errors.Is(err, context.DeadlineExceeded) ||
			failure.IsPermanent(err) ||
			command.IsRejected(err) {
			return false
		}
		return true
	}

	recPoisonPub := &pgPoisonPublisher{pool: pool, table: receptionPersist.PoisonMessagesTable, logger: logger}
	conPoisonPub := &pgPoisonPublisher{pool: pool, table: consultationPersist.PoisonMessagesTable, logger: logger}

	// Because PoisonQueue wraps Retry, any error reaching PoisonQueue is either permanent/rejected
	// or has already exhausted bounded retries; persist all of them except context shutdown errors.
	shouldPoison := func(err error) bool {
		return err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
	}
	recPoisonMW, err := middleware.PoisonQueueWithFilter(recPoisonPub, "eventsalsa.poison.reception", shouldPoison)
	if err != nil {
		return nil, err
	}
	conPoisonMW, err := middleware.PoisonQueueWithFilter(conPoisonPub, "eventsalsa.poison.consultation", shouldPoison)
	if err != nil {
		return nil, err
	}

	retryMW := middleware.Retry{
		MaxRetries:      4,
		InitialInterval: 100 * time.Millisecond,
		MaxInterval:     1 * time.Second,
		ShouldRetry:     func(params middleware.RetryParams) bool { return shouldRetry(params.Err) },
		Logger:          wmLogger,
	}

	hCalled := router.AddConsumerHandler(
		"consultation.patient_called",
		receptionEvents.TopicPatientCalledV1,
		conSub,
		consultationSubs.NewPatientCalledHandler(cmdBus, transitEnv),
	)
	hCalled.AddMiddleware(conPoisonMW, retryMW.Middleware, middleware.Recoverer)

	findConsultations := func(ctx context.Context, patientID uuid.UUID) ([]uuid.UUID, error) {
		rows, err := pool.Query(ctx, `
			SELECT consultation_id
			FROM consultation.consultation_records
			WHERE patient_id = $1 AND status <> 'erased'
		`, patientID.String())
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []uuid.UUID
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return nil, err
			}
			id, err := uuid.Parse(s)
			if err != nil {
				return nil, err
			}
			out = append(out, id)
		}
		return out, rows.Err()
	}

	hErased := router.AddConsumerHandler(
		"consultation.patient_erased",
		receptionEvents.TopicPatientErasedV1,
		conSub,
		consultationSubs.NewPatientErasedHandler(cmdBus, findConsultations),
	)
	hErased.AddMiddleware(conPoisonMW, retryMW.Middleware, middleware.Recoverer)

	hRecorded := router.AddConsumerHandler(
		"reception.consultation_recorded",
		consultationEvents.TopicConsultationRecordedV1,
		recSub,
		receptionSubs.NewConsultationRecordedHandler(cmdBus),
	)
	hRecorded.AddMiddleware(recPoisonMW, retryMW.Middleware, middleware.Recoverer)

	// Consumer daemons (one per bounded context store).
	recReg := consumer.NewRegistry()
	if err := recReg.AddReactor(
		receptionReactors.NewOutboundRelay(pool, recCrypto, recFieldCodec, transitEnv, publisher),
		consumer.OnEventTypes("PatientCalled", "PatientErased"),
		consumer.WithStartFromBeginning(),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(consumerPoisonHandler(pool, receptionPersist.PoisonMessagesTable, logger)),
	); err != nil {
		return nil, err
	}
	recDaemon, err := consumer.New(pool, recStore, recReg,
		consumer.WithInstancesTable(receptionPersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(receptionPersist.ConsumerAssignmentsTbl),
		consumer.WithCheckpointsTable(receptionPersist.ConsumerCheckpointsTbl),
		consumer.WithLeaderLeasesTable(receptionPersist.ConsumerLeaderLeasesT),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	)
	if err != nil {
		return nil, err
	}

	conReg := consumer.NewRegistry()
	if err := conReg.AddReactor(
		consultationReactors.NewOutboundRelay(pool, conCrypto, conFieldCodec, publisher),
		consumer.OnEventTypes("ConsultationRecorded"),
		consumer.WithStartFromBeginning(),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(consumerPoisonHandler(pool, consultationPersist.PoisonMessagesTable, logger)),
	); err != nil {
		return nil, err
	}
	conDaemon, err := consumer.New(pool, conStore, conReg,
		consumer.WithInstancesTable(consultationPersist.ConsumerInstancesTable),
		consumer.WithAssignmentsTable(consultationPersist.ConsumerAssignmentsTbl),
		consumer.WithCheckpointsTable(consultationPersist.ConsumerCheckpointsTbl),
		consumer.WithLeaderLeasesTable(consultationPersist.ConsumerLeaderLeasesT),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
	)
	if err != nil {
		return nil, err
	}

	// OpenAPI + ogen REST server.
	secHandler := rest.NewSecurityHandler(rest.AuthConfig{
		ReceptionStaffToken: cfg.ReceptionStaffToken,
		PrivacyOfficerToken: cfg.PrivacyOfficerToken,
		ClinicianToken:      cfg.ClinicianToken,
	}, queryBus)
	restHandler := rest.NewHandler(cmdBus, queryBus)
	oasServer, err := gen.NewServer(
		restHandler,
		secHandler,
		gen.WithErrorHandler(rest.OgenErrorHandler),
		gen.WithNotFound(rest.NotFoundHandler),
		gen.WithMethodNotAllowed(rest.MethodNotAllowedHandler),
	)
	if err != nil {
		return nil, err
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           oasServer,
		ReadHeaderTimeout: 10 * time.Second,
	}

	return &App{
		HTTPServer:         httpServer,
		Pool:               pool,
		ReceptionDaemon:    recDaemon,
		ConsultationDaemon: conDaemon,
		Router:             router,
		Publisher:          publisher,
		ReceptionSub:       recSub,
		ConsultationSub:    conSub,
		Logger:             logger,
	}, nil
}

func ensureJetStreamStreams(natsURL string) error {
	nc, err := nats.Connect(natsURL, nats.Timeout(10*time.Second))
	if err != nil {
		return err
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		return err
	}
	streams := []struct {
		name     string
		subjects []string
	}{
		{"RECEPTION_INTEGRATION", []string{"reception.integration.>"}},
		{"CONSULTATION_INTEGRATION", []string{"consultation.integration.>"}},
	}
	for _, s := range streams {
		_, err := js.StreamInfo(s.name)
		if err == nats.ErrStreamNotFound {
			if _, err := js.AddStream(&nats.StreamConfig{
				Name:      s.name,
				Subjects:  s.subjects,
				Retention: nats.LimitsPolicy,
				Storage:   nats.FileStorage,
			}); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
	}
	return nil
}

// Run starts background daemons, broker router, and HTTP server until ctx is cancelled.
func (a *App) Run(ctx context.Context) error {
	daemonCtx, cancelDaemons := context.WithCancel(ctx)
	defer cancelDaemons()

	errCh := make(chan error, 4)

	go func() {
		if err := a.Router.Run(daemonCtx); err != nil {
			errCh <- fmt.Errorf("router: %w", err)
		}
	}()
	select {
	case <-a.Router.Running():
		a.Logger.Info("watermill router running")
	case err := <-errCh:
		cancelDaemons()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}

	go func() {
		if err := a.ReceptionDaemon.Start(daemonCtx); err != nil && daemonCtx.Err() == nil {
			errCh <- fmt.Errorf("reception daemon: %w", err)
		}
	}()
	go func() {
		if err := a.ConsultationDaemon.Start(daemonCtx); err != nil && daemonCtx.Err() == nil {
			errCh <- fmt.Errorf("consultation daemon: %w", err)
		}
	}()

	readyCtx, cancelReady := context.WithTimeout(ctx, 15*time.Second)
	defer cancelReady()
	if err := a.ReceptionDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("reception daemon ready: %w", err)
	}
	if err := a.ConsultationDaemon.WaitReady(readyCtx); err != nil {
		return fmt.Errorf("consultation daemon ready: %w", err)
	}

	go func() {
		a.Logger.Info("clinic backend listening", "addr", a.HTTPServer.Addr)
		if err := a.HTTPServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- fmt.Errorf("http server: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
	case err := <-errCh:
		cancelDaemons()
		return err
	}

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	_ = a.HTTPServer.Shutdown(shutdownCtx)
	cancelDaemons()
	_ = a.Router.Close()
	_ = a.ReceptionSub.Close()
	_ = a.ConsultationSub.Close()
	_ = a.Publisher.Close()
	a.Pool.Close()
	return nil
}
