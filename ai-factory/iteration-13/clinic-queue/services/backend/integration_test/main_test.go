//go:build integration

package integration_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nats-io/nats.go"
	tcnats "github.com/testcontainers/testcontainers-go/modules/nats"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"go.uber.org/fx"
	"golang.org/x/sync/errgroup"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	conmsg "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/messaging"
	conpersistence "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
	conreactors "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/reactors"
	consubs "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/subscribers"
	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	recmsg "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/messaging"
	recpersistence "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recreactors "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/reactors"
	recsubs "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/subscribers"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/delivery"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

type testEnv struct {
	app           *fx.App
	recorder      *choreo.Recorder
	cmdBus        *command.Bus
	queryBus      *query.Bus
	pools         *bootstrap.DBPools
	adminPool     *pgxpool.Pool
	cryptoB       *bootstrap.CryptoBundle
	recKS         *encpostgres.Store
	recDLQ        *dlqpostgres.DLQ
	conDLQ        *dlqpostgres.DLQ
	natsURL       string
	authPriv      ed25519.PrivateKey
	verifier      *auth.Verifier
	rawPub        message.Publisher
	cancelWorkers context.CancelFunc
	workerGroup   *errgroup.Group
	recRouter     *message.Router
	conRouter     *message.Router
}

var env *testEnv

func TestMain(m *testing.M) {
	ctx := context.Background()
	code := 1
	func() {
		te, cleanup, err := setupTestEnv(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "setup integration test env: %v\n", err)
			return
		}
		defer cleanup()
		env = te
		code = m.Run()
		if code == 0 {
			if outPath := strings.TrimSpace(os.Getenv("CHOREO_TRACE_OUT")); outPath != "" {
				if err := te.recorder.WriteSnapshotOrRaw(outPath); err != nil {
					fmt.Fprintf(os.Stderr, "write CHOREO_TRACE_OUT: %v\n", err)
					code = 1
				}
			}
		}
	}()
	os.Exit(code)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func setupTestEnv(ctx context.Context) (*testEnv, func(), error) {
	var cleanups []func()
	cleanup := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	pgPass, err := randomHex(16)
	if err != nil {
		return nil, cleanup, err
	}
	pgContainer, err := tcpostgres.Run(ctx,
		"postgres:17-alpine",
		tcpostgres.WithDatabase("clinic_queue"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword(pgPass),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		return nil, cleanup, fmt.Errorf("start postgres container: %w", err)
	}
	cleanups = append(cleanups, func() { _ = pgContainer.Terminate(context.Background()) })

	adminDSN, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return nil, cleanup, err
	}
	adminPool, err := pgxpool.New(ctx, adminDSN)
	if err != nil {
		return nil, cleanup, err
	}
	cleanups = append(cleanups, adminPool.Close)

	natsContainer, err := tcnats.Run(ctx, "nats:2.11-alpine")
	if err != nil {
		return nil, cleanup, fmt.Errorf("start nats container: %w", err)
	}
	cleanups = append(cleanups, func() { _ = natsContainer.Terminate(context.Background()) })
	natsURL, err := natsContainer.ConnectionString(ctx)
	if err != nil {
		return nil, cleanup, err
	}

	// Provision isolated DB roles out-of-band.
	migratorPW, _ := randomHex(16)
	rwPW, _ := randomHex(16)
	roPW, _ := randomHex(16)
	recWPW, _ := randomHex(16)
	conWPW, _ := randomHex(16)

	roleStmts := []string{
		`REVOKE ALL ON SCHEMA public FROM PUBLIC`,
		`CREATE ROLE app_migrator LOGIN`,
		`CREATE ROLE app_rw LOGIN NOINHERIT`,
		`CREATE ROLE app_ro LOGIN NOINHERIT`,
		`CREATE ROLE reception_rw NOLOGIN`,
		`CREATE ROLE reception_ro NOLOGIN`,
		`CREATE ROLE consultations_rw NOLOGIN`,
		`CREATE ROLE consultations_ro NOLOGIN`,
		`CREATE ROLE reception_worker LOGIN INHERIT`,
		`CREATE ROLE consultations_worker LOGIN INHERIT`,
		`GRANT reception_rw TO app_rw`,
		`GRANT reception_ro TO app_ro`,
		`GRANT consultations_rw TO app_rw`,
		`GRANT consultations_ro TO app_ro`,
		`GRANT reception_rw TO reception_worker`,
		`GRANT consultations_rw TO consultations_worker`,
		`GRANT CREATE ON DATABASE clinic_queue TO app_migrator`,
		fmt.Sprintf("ALTER ROLE app_migrator PASSWORD '%s'", migratorPW),
		fmt.Sprintf("ALTER ROLE app_rw PASSWORD '%s'", rwPW),
		fmt.Sprintf("ALTER ROLE app_ro PASSWORD '%s'", roPW),
		fmt.Sprintf("ALTER ROLE reception_worker PASSWORD '%s'", recWPW),
		fmt.Sprintf("ALTER ROLE consultations_worker PASSWORD '%s'", conWPW),
	}
	for _, stmt := range roleStmts {
		if _, err := adminPool.Exec(ctx, stmt); err != nil {
			return nil, cleanup, fmt.Errorf("provision roles: %w", err)
		}
	}

	host, err := pgContainer.Host(ctx)
	if err != nil {
		return nil, cleanup, err
	}
	port, err := pgContainer.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return nil, cleanup, err
	}
	dsnFor := func(user, pw string) string {
		return fmt.Sprintf("postgres://%s:%s@%s:%s/clinic_queue?sslmode=disable", user, pw, host, port.Port())
	}

	if err := bootstrap.RunMigrations(ctx, dsnFor("app_migrator", migratorPW)); err != nil {
		return nil, cleanup, err
	}
	if err := bootstrap.EnsureJetStreamStreams(natsURL); err != nil {
		return nil, cleanup, err
	}

	pubKey, privKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, cleanup, err
	}
	der, err := x509.MarshalPKIXPublicKey(pubKey)
	if err != nil {
		return nil, cleanup, err
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))

	kekBytes := make([]byte, 32)
	_, _ = rand.Read(kekBytes)
	bidxBytes := make([]byte, 32)
	_, _ = rand.Read(bidxBytes)
	pepperBytes := make([]byte, 32)
	_, _ = rand.Read(pepperBytes)

	cfg := config.ServerConfig{
		HTTPAddr:                       ":0",
		LogLevel:                       slog.LevelWarn,
		DatabaseURL:                    config.Secret(dsnFor("app_rw", rwPW)),
		DatabaseROURL:                  config.Secret(dsnFor("app_ro", roPW)),
		ReceptionWorkerDatabaseURL:     config.Secret(dsnFor("reception_worker", recWPW)),
		ConsultationsWorkerDatabaseURL: config.Secret(dsnFor("consultations_worker", conWPW)),
		NATSURL:                        config.Secret(natsURL),
		KEKRing:                        config.KEKRing{CurrentID: "k1", Keys: map[string][]byte{"k1": kekBytes}},
		BlindIndexHMACKey:              config.Secret(bidxBytes),
		KioskCredentialPepper:          config.Secret(pepperBytes),
		AuthPublicKeyPEM:               pubPEM,
		AuthIssuer:                     "clinic-test",
		AuthAudience:                   "clinic-queue",
		KeyCacheTTL:                    5 * time.Second,
		KeyCacheMaxEntries:             256,
		ReceptionPatientSnapshotEvery:  25,
		ReceptionQueueSnapshotEvery:    50,
		ReceptionCredentialSnapEvery:   10,
		ConsultationsPatientSnapEvery:  25,
		ConsultationsConsultSnapEvery:  25,
	}

	rec, err := choreo.NewRecorder()
	if err != nil {
		return nil, cleanup, err
	}

	rawCmdMW, err := trace.RoutedCommandMiddleware(
		rec,
		resolveCommandBC,
		trace.WithActorExtractor(auth.ActorFromContext),
		trace.WithCommandNamer(commandName),
	)
	if err != nil {
		return nil, cleanup, err
	}
	// Keep non-scenario probes (empty FlowKey) out of the exported CHOREO_TRACE_OUT snapshot
	// while still executing the exact same real production command handlers.
	cmdMW := func(next command.UntypedFunc) command.UntypedFunc {
		traced := rawCmdMW(next)
		return func(ctx context.Context, cmd any) error {
			if st, ok := choreo.TraceStateFromContext(ctx); ok && st.FlowKey != "" {
				return traced(ctx, cmd)
			}
			return next(ctx, cmd)
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	wmLogger := bootstrap.NewWatermillLogger(logger)
	rawPub, err := wmnats.NewPublisher(wmnats.PublisherConfig{
		URL:       natsURL,
		Marshaler: &wmnats.NATSMarshaler{},
		JetStream: wmnats.JetStreamConfig{AutoProvision: false, TrackMsgID: false},
	}, wmLogger)
	if err != nil {
		return nil, cleanup, err
	}
	cleanups = append(cleanups, func() { _ = rawPub.Close() })
	tracedPub := newTracedPublisher(rec, rawPub)

	var (
		cmdBus   *command.Bus
		queryBus *query.Bus
		pools    *bootstrap.DBPools
		cryptoB  *bootstrap.CryptoBundle
		verifier *auth.Verifier
		recRaw   *storepostgres.Store
		conRaw   *storepostgres.Store
		recKS    *encpostgres.Store
		recDLQ   *dlqpostgres.DLQ
		conDLQ   *dlqpostgres.DLQ
		recCodec *recpersistence.EventCodec
		conCodec *conpersistence.EventCodec
		recOut   recmsg.OutboundPublisher
		conOut   conmsg.OutboundPublisher
	)

	type extractParams struct {
		fx.In
		CmdBus   *command.Bus
		QueryBus *query.Bus
		Pools    *bootstrap.DBPools
		Crypto   *bootstrap.CryptoBundle
		Verifier *auth.Verifier
		RecRaw   *storepostgres.Store `name:"reception_raw_store"`
		ConRaw   *storepostgres.Store `name:"consultations_raw_store"`
		RecKS    *encpostgres.Store   `name:"reception_key_store"`
		RecDLQ   *dlqpostgres.DLQ     `name:"reception_dlq_store"`
		ConDLQ   *dlqpostgres.DLQ     `name:"consultations_dlq_store"`
		RecCodec *recpersistence.EventCodec
		ConCodec *conpersistence.EventCodec
		RecOut   recmsg.OutboundPublisher
		ConOut   conmsg.OutboundPublisher
	}

	app := fx.New(
		fx.NopLogger,
		fx.Supply(cfg),
		fx.Provide(
			func() message.Publisher { return tracedPub },
			fx.Annotated{Group: "command_middlewares", Target: func() command.Middleware { return cmdMW }},
		),
		bootstrap.CoreModule(),
		fx.Decorate(
			func(in struct {
				fx.In
				Inner store.EventStore `name:"reception_store"`
			}) struct {
				fx.Out
				Store store.EventStore `name:"reception_store"`
			} {
				return struct {
					fx.Out
					Store store.EventStore `name:"reception_store"`
				}{Store: newFlowScopedEventStore(rec, "reception", in.Inner)}
			},
			func(in struct {
				fx.In
				Inner store.EventStore `name:"consultations_store"`
			}) struct {
				fx.Out
				Store store.EventStore `name:"consultations_store"`
			} {
				return struct {
					fx.Out
					Store store.EventStore `name:"consultations_store"`
				}{Store: newFlowScopedEventStore(rec, "consultations", in.Inner)}
			},
			wrapInlineProjectionNamed(rec, "reception", "reception.patient_directory", "patient_directory"),
			wrapInlineProjectionNamed(rec, "reception", "reception.queue_board", "queue_board"),
			wrapInlineProjectionNamed(rec, "reception", "reception.kiosk_credentials", "kiosk_credentials"),
			wrapInlineProjectionNamed(rec, "consultations", "consultations.patient_profiles", "patient_profiles"),
			wrapInlineProjectionNamed(rec, "consultations", "consultations.consultation_summaries", "consultation_summaries"),
		),
		fx.Populate(),
		fx.Invoke(func(p extractParams) {
			cmdBus, queryBus, pools, cryptoB, verifier = p.CmdBus, p.QueryBus, p.Pools, p.Crypto, p.Verifier
			recRaw, conRaw, recKS, recDLQ, conDLQ = p.RecRaw, p.ConRaw, p.RecKS, p.RecDLQ, p.ConDLQ
			recCodec, conCodec, recOut, conOut = p.RecCodec, p.ConCodec, p.RecOut, p.ConOut
		}),
	)
	if err := app.Start(ctx); err != nil {
		return nil, cleanup, fmt.Errorf("start fx app: %w", err)
	}
	cleanups = append(cleanups, func() { _ = app.Stop(context.Background()) })

	// Wire traced consumer daemons & JetStream routers wrapping REAL production reactors & subscribers.
	recPoison := recreactors.NewConsumerPoisonHandler(pools.ReceptionWorker, recDLQ, 3)
	recRegistry := consumer.NewRegistry()
	wrappedRecRelay, err := trace.WrapReactor(rec, "reception", recreactors.NewOutboundRelay(pools.ReceptionWorker, recCodec, recKS, recOut), trace.WithReactorAsRelay())
	if err != nil {
		return nil, cleanup, err
	}
	rawLockout := recreactors.NewKioskLockoutPolicy(pools.ReceptionWorker, recCodec, cmdBus)
	wrappedLockoutInner, err := trace.WrapReactor(rec, "reception", rawLockout, trace.WithPolicyName("KioskCredentialLockoutPolicy"))
	if err != nil {
		return nil, cleanup, err
	}
	wrappedLockout := &flowScopedReactor{rec: rec, raw: rawLockout, traced: wrappedLockoutInner}
	rawErasure := recreactors.NewKioskErasurePolicy(pools.ReceptionWorker, recCodec, cmdBus)
	wrappedErasureInner, err := trace.WrapReactor(rec, "reception", rawErasure, trace.WithPolicyName("KioskCredentialErasurePolicy"))
	if err != nil {
		return nil, cleanup, err
	}
	wrappedErasure := &flowScopedReactor{
		rec:    rec,
		raw:    rawErasure,
		traced: wrappedErasureInner,
		guard: func(gCtx context.Context, pe store.PersistedEvent) bool {
			var hasActive bool
			if err := pools.ReceptionWorker.QueryRow(gCtx, `
				SELECT EXISTS (SELECT 1 FROM reception.kiosk_credentials WHERE patient_id = $1 AND status = 'active')
			`, pe.StreamID).Scan(&hasActive); err != nil {
				return true
			}
			return hasActive
		},
	}
	if err := recRegistry.Add(wrappedRecRelay, consumer.OnEventTypes("PatientRegistered", "PatientErased", "QueueEntryCalled", "QueueEntryCancelled", "QueueEntryMarkedNoShow"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(recPoison)); err != nil {
		return nil, cleanup, err
	}
	if err := recRegistry.Add(wrappedLockout, consumer.OnEventTypes("KioskCredentialVerificationFailed"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(recPoison)); err != nil {
		return nil, cleanup, err
	}
	if err := recRegistry.Add(wrappedErasure, consumer.OnEventTypes("PatientErased"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(recPoison)); err != nil {
		return nil, cleanup, err
	}
	recDaemon, err := consumer.New(pools.ReceptionWorker, recRaw, recRegistry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(recpersistence.InstancesTable),
		consumer.WithAssignmentsTable(recpersistence.AssignmentsTable),
		consumer.WithCheckpointsTable(recpersistence.CheckpointsTable),
		consumer.WithLeaderLeasesTable(recpersistence.LeaderLeasesTable),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithMaxPollInterval(200*time.Millisecond),
		consumer.WithHeartbeatInterval(200*time.Millisecond),
		consumer.WithRebalanceInterval(50*time.Millisecond),
	)
	if err != nil {
		return nil, cleanup, err
	}

	conPoison := conreactors.NewConsumerPoisonHandler(pools.ConsultationsWorker, conDLQ, 3)
	conRegistry := consumer.NewRegistry()
	wrappedConRelay, err := trace.WrapReactor(rec, "consultations", conreactors.NewOutboundRelay(pools.ConsultationsWorker, conCodec, conOut), trace.WithReactorAsRelay())
	if err != nil {
		return nil, cleanup, err
	}
	if err := conRegistry.Add(wrappedConRelay, consumer.OnEventTypes("ConsultationCompleted"), consumer.WithStartFromHead(), consumer.WithMaxRetries(3), consumer.WithPoisonHandler(conPoison)); err != nil {
		return nil, cleanup, err
	}
	conDaemon, err := consumer.New(pools.ConsultationsWorker, conRaw, conRegistry,
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithInstancesTable(conpersistence.InstancesTable),
		consumer.WithAssignmentsTable(conpersistence.AssignmentsTable),
		consumer.WithCheckpointsTable(conpersistence.CheckpointsTable),
		consumer.WithLeaderLeasesTable(conpersistence.LeaderLeasesTable),
		consumer.WithPollInterval(50*time.Millisecond),
		consumer.WithMaxPollInterval(200*time.Millisecond),
		consumer.WithHeartbeatInterval(200*time.Millisecond),
		consumer.WithRebalanceInterval(50*time.Millisecond),
	)
	if err != nil {
		return nil, cleanup, err
	}

	makeSub := func(durablePrefix string) (message.Subscriber, error) {
		return wmnats.NewSubscriber(wmnats.SubscriberConfig{
			URL:              natsURL,
			QueueGroupPrefix: durablePrefix,
			SubscribersCount: 1,
			CloseTimeout:     5 * time.Second,
			AckWaitTimeout:   15 * time.Second,
			Unmarshaler:      &wmnats.NATSMarshaler{},
			JetStream: wmnats.JetStreamConfig{
				AutoProvision: false,
				DurablePrefix: durablePrefix,
				DurableCalculator: func(prefix, topic string) string {
					return prefix + "_" + strings.ReplaceAll(topic, ".", "_")
				},
				SubscribeOptions: []nats.SubOpt{nats.DeliverAll(), nats.ManualAck()},
			},
		}, wmLogger)
	}

	retryMW := middleware.Retry{
		MaxRetries:          3,
		InitialInterval:     20 * time.Millisecond,
		MaxInterval:         100 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.25,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil && !command.IsRejected(p.Err) && !failure.IsPermanent(p.Err)
		},
	}

	recRouter, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, cleanup, err
	}
	recSubs := []struct {
		name, topic, acl, policy string
		fn                       func(*message.Message) ([]*message.Message, error)
	}{
		{"reception_consultation_completed", conpublic.TopicConsultationCompleted, "ConsultationCompleted Inbound ACL", "ConsultationCompletedInboundPolicy", recsubs.NewConsultationCompletedSubscriber(cmdBus).Handle},
		{"reception_consultation_completed_v2", conpublic.TopicConsultationCompletedV2, "ConsultationCompleted Inbound ACL", "ConsultationCompletedInboundPolicy", recsubs.NewConsultationCompletedV2Subscriber(cmdBus).Handle},
	}
	for _, sp := range recSubs {
		sub, sErr := makeSub("it_" + sp.name)
		if sErr != nil {
			return nil, cleanup, sErr
		}
		h := recRouter.AddConsumerHandler(
			sp.name,
			sp.topic,
			sub,
			wrapInboundSubscriber(rec, "reception", sp.topic, sp.acl, sp.policy, sp.fn),
		)
		h.AddMiddleware(
			recmsg.NewWatermillDLQMiddleware(pools.ReceptionWorker, recDLQ, sp.name, sp.topic, 3, failure.IsPermanent),
			retryMW.Middleware,
			middleware.Recoverer,
		)
	}

	conRouter, err := message.NewRouter(message.RouterConfig{}, wmLogger)
	if err != nil {
		return nil, cleanup, err
	}
	conSubs := []struct {
		name, topic, acl, policy string
		fn                       func(*message.Message) ([]*message.Message, error)
		guard                    func(*message.Message) bool
	}{
		{"consultations_patient_registered", recpublic.TopicPatientRegistered, "PatientRegistered Inbound ACL", "PatientRegisteredInboundPolicy", consubs.NewPatientRegisteredSubscriber(cmdBus, cryptoB.Envelope).Handle, nil},
		{"consultations_patient_erased", recpublic.TopicPatientErased, "PatientErased Inbound ACL", "PatientErasedInboundPolicy", consubs.NewPatientErasedSubscriber(cmdBus).Handle, nil},
		{"consultations_queue_entry_called", recpublic.TopicQueueEntryCalled, "QueueEntryCalled Inbound ACL", "QueueEntryCalledInboundPolicy", consubs.NewQueueEntryCalledSubscriber(cmdBus).Handle, nil},
		{"consultations_queue_entry_called_v2", recpublic.TopicQueueEntryCalledV2, "QueueEntryCalled Inbound ACL", "QueueEntryCalledInboundPolicy", consubs.NewQueueEntryCalledV2Subscriber(cmdBus).Handle, nil},
		{"consultations_queue_entry_closed", recpublic.TopicQueueEntryClosed, "QueueEntryClosed Inbound ACL", "QueueEntryClosedInboundPolicy", consubs.NewQueueEntryClosedSubscriber(cmdBus).Handle, queueEntryClosedPendingGuard(pools.ConsultationsWorker)},
	}
	for _, sp := range conSubs {
		sub, sErr := makeSub("it_" + sp.name)
		if sErr != nil {
			return nil, cleanup, sErr
		}
		h := conRouter.AddConsumerHandler(
			sp.name,
			sp.topic,
			sub,
			wrapInboundSubscriber(rec, "consultations", sp.topic, sp.acl, sp.policy, sp.fn, sp.guard),
		)
		h.AddMiddleware(
			conmsg.NewWatermillDLQMiddleware(pools.ConsultationsWorker, conDLQ, sp.name, sp.topic, 3, failure.IsPermanent),
			retryMW.Middleware,
			middleware.Recoverer,
		)
	}

	runCtx, cancelWorkers := context.WithCancel(context.Background())
	wg, gCtx := errgroup.WithContext(runCtx)
	wg.Go(func() error { return recDaemon.Start(gCtx) })
	wg.Go(func() error { return conDaemon.Start(gCtx) })
	wg.Go(func() error { return recRouter.Run(gCtx) })
	wg.Go(func() error { return conRouter.Run(gCtx) })

	readyCtx, cancelReady := context.WithTimeout(ctx, 15*time.Second)
	defer cancelReady()
	if err := recDaemon.WaitReady(readyCtx); err != nil {
		cancelWorkers()
		return nil, cleanup, fmt.Errorf("reception daemon ready: %w", err)
	}
	if err := conDaemon.WaitReady(readyCtx); err != nil {
		cancelWorkers()
		return nil, cleanup, fmt.Errorf("consultations daemon ready: %w", err)
	}
	<-recRouter.Running()
	<-conRouter.Running()

	cleanups = append(cleanups, func() {
		cancelWorkers()
		_ = recRouter.Close()
		_ = conRouter.Close()
		_ = wg.Wait()
	})

	_ = pgx.ErrNoRows
	_ = delivery.OperationRoles

	return &testEnv{
		app:           app,
		recorder:      rec,
		cmdBus:        cmdBus,
		queryBus:      queryBus,
		pools:         pools,
		adminPool:     adminPool,
		cryptoB:       cryptoB,
		recKS:         recKS,
		recDLQ:        recDLQ,
		conDLQ:        conDLQ,
		natsURL:       natsURL,
		authPriv:      privKey,
		verifier:      verifier,
		rawPub:        rawPub,
		cancelWorkers: cancelWorkers,
		workerGroup:   wg,
		recRouter:     recRouter,
		conRouter:     conRouter,
	}, cleanup, nil
}
