//go:build integration

package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"eventsalsa.dev/choreo"
	"eventsalsa.dev/choreo/trace"
	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"
	storepostgres "eventsalsa.dev/store/postgres"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"

	"clinic-queue/backend/internal/component/consultation/infra/subscribers"
	"clinic-queue/backend/internal/component/reception/infra/reactors"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

type testMessaging struct {
	publisher  *capturePublisher
	pubSub     *gochannel.GoChannel
	router     *message.Router
	daemon     *consumer.Daemon
	cancel     context.CancelFunc
	routerDone chan error
	daemonDone chan error
}

func newTestMessaging(
	t *testing.T,
	crypto *testCrypto,
	rec *choreo.Recorder,
	rawReceptionEventStore *storepostgres.Store,
	commandBus *command.Bus,
) (*testMessaging, error) {
	logger := watermill.NopLogger{}
	pubSub := gochannel.NewGoChannel(gochannel.Config{OutputChannelBuffer: 1024}, logger)
	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	poisonMiddleware, err := middleware.PoisonQueueWithFilter(pubSub, testPoisonTopic, func(error) bool { return true })
	if err != nil {
		return nil, err
	}
	retryMiddleware := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 20 * time.Millisecond,
		MaxInterval:     500 * time.Millisecond,
		Multiplier:      2,
		Logger:          logger,
		ShouldRetry: func(params middleware.RetryParams) bool {
			return !failure.IsPermanent(params.Err) && !command.IsRejected(params.Err)
		},
	}

	patientCalledSubscriber := &subscribers.PatientCalledSubscriber{
		Envelope: crypto.transitEnvelope,
		Bus:      commandBus,
	}
	patientErasedSubscriber := &subscribers.PatientErasedSubscriber{
		Bus: commandBus,
	}
	addHandler := func(name, topic string, handlerFunc message.NoPublishHandlerFunc) {
		h := router.AddConsumerHandler(name, topic, pubSub, handlerFunc)
		h.AddMiddleware(poisonMiddleware, retryMiddleware.Middleware, middleware.Recoverer)
	}
	addHandler(
		"consultation.patient_called_subscriber",
		publicevents.TopicPatientCalledV1,
		wrapInboundSubscriberTrace(rec, publicevents.TopicPatientCalledV1, patientCalledSubscriber.HandleMessage),
	)
	addHandler(
		"consultation.patient_erased_subscriber",
		publicevents.TopicPatientErasedV1,
		wrapInboundSubscriberTrace(rec, publicevents.TopicPatientErasedV1, patientErasedSubscriber.HandleMessage),
	)
	router.AddConsumerHandler("consultation.poison_sink", testPoisonTopic, pubSub, func(*message.Message) error {
		return nil
	})

	publisher := &capturePublisher{next: pubSub, rec: rec}
	patientCalledRelay := &reactors.PatientCalledRelay{
		DB:              testPool,
		Keys:            crypto.receptionKeys,
		TransitEnvelope: crypto.transitEnvelope,
		Publisher:       publisher,
	}
	patientErasedRelay := &reactors.PatientErasedRelay{
		DB:        testPool,
		Keys:      crypto.receptionKeys,
		Publisher: publisher,
	}

	poisonHandler := func(context.Context, string, []store.PersistedEvent, error) error {
		return nil
	}
	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		trace.WrapReactor(rec, "reception", patientCalledRelay, trace.WithReactorAsRelay()),
		consumer.OnStreamTypes("queue_entry"),
		consumer.OnEventTypes("PatientCalled"),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, err
	}
	if err := registry.AddReactor(
		trace.WrapReactor(rec, "reception", patientErasedRelay, trace.WithReactorAsRelay()),
		consumer.OnStreamTypes("patient"),
		consumer.OnEventTypes("PatientErased"),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return nil, err
	}
	daemon := consumer.New(
		testPool,
		rawReceptionEventStore,
		registry,
		consumer.WithInstancesTable("reception.consumer_instances"),
		consumer.WithAssignmentsTable("reception.consumer_assignments"),
		consumer.WithCheckpointsTable("reception.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("reception.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(20*time.Millisecond),
		consumer.WithDispatcherInterval(20*time.Millisecond),
		consumer.WithRebalanceInterval(50*time.Millisecond),
		consumer.WithBatchSize(100),
		consumer.WithLogger(store.NoOpLogger{}),
	)

	runCtx, cancel := context.WithCancel(context.Background())
	routerDone := make(chan error, 1)
	go func() {
		routerDone <- router.Run(runCtx)
	}()
	select {
	case <-router.Running():
	case err := <-routerDone:
		cancel()
		return nil, err
	case <-time.After(5 * time.Second):
		cancel()
		return nil, errors.New("watermill router did not start in time")
	}

	daemonDone := make(chan error, 1)
	go func() {
		daemonDone <- daemon.Start(runCtx)
	}()
	readyCtx, readyCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer readyCancel()
	if err := daemon.WaitReady(readyCtx); err != nil {
		cancel()
		_ = router.Close()
		daemon.Stop()
		_ = pubSub.Close()
		return nil, err
	}

	return &testMessaging{
		publisher:  publisher,
		pubSub:     pubSub,
		router:     router,
		daemon:     daemon,
		cancel:     cancel,
		routerDone: routerDone,
		daemonDone: daemonDone,
	}, nil
}
