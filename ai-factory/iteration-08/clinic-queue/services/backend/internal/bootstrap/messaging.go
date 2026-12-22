package bootstrap

import (
	"context"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"clinic-queue/backend/internal/component/consultation/infra/subscribers"
	"clinic-queue/backend/internal/component/reception/infra/reactors"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

const poisonTopic = "eventsalsa.poison"

type messagingRuntime struct {
	pubSub *gochannel.GoChannel
	router *message.Router
	daemon *consumer.Daemon
}

func newMessagingRuntime(
	cfg Config,
	pool *pgxpool.Pool,
	crypto *cryptoRuntime,
	persistenceRuntime *persistenceRuntime,
	commandBus *command.Bus,
) (*messagingRuntime, error) {
	logger := watermill.NopLogger{}
	pubSub := gochannel.NewGoChannel(gochannel.Config{OutputChannelBuffer: 1024}, logger)

	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		_ = pubSub.Close()
		return nil, err
	}
	fail := func(err error) (*messagingRuntime, error) {
		_ = router.Close()
		_ = pubSub.Close()
		return nil, err
	}
	poisonMiddleware, err := middleware.PoisonQueueWithFilter(pubSub, poisonTopic, func(error) bool { return true })
	if err != nil {
		return fail(err)
	}
	retryMiddleware := middleware.Retry{
		MaxRetries:      3,
		InitialInterval: 50 * time.Millisecond,
		MaxInterval:     time.Second,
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
	addHandler("consultation.patient_called_subscriber", publicevents.TopicPatientCalledV1, patientCalledSubscriber.HandleMessage)
	addHandler("consultation.patient_erased_subscriber", publicevents.TopicPatientErasedV1, patientErasedSubscriber.HandleMessage)
	router.AddConsumerHandler("consultation.poison_sink", poisonTopic, pubSub, func(*message.Message) error {
		return nil
	})

	patientCalledRelay := &reactors.PatientCalledRelay{
		DB:              pool,
		Keys:            crypto.receptionKeys,
		TransitEnvelope: crypto.transitEnvelope,
		Publisher:       pubSub,
	}
	patientErasedRelay := &reactors.PatientErasedRelay{
		DB:        pool,
		Keys:      crypto.receptionKeys,
		Publisher: pubSub,
	}

	poisonHandler := func(context.Context, string, []store.PersistedEvent, error) error {
		return nil
	}
	registry := consumer.NewRegistry()
	if err := registry.AddReactor(
		patientCalledRelay,
		consumer.OnStreamTypes("queue_entry"),
		consumer.OnEventTypes("PatientCalled"),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return fail(err)
	}
	if err := registry.AddReactor(
		patientErasedRelay,
		consumer.OnStreamTypes("patient"),
		consumer.OnEventTypes("PatientErased"),
		consumer.WithMaxRetries(5),
		consumer.WithPoisonHandler(poisonHandler),
	); err != nil {
		return fail(err)
	}
	daemon := consumer.New(
		pool,
		persistenceRuntime.receptionEventStore,
		registry,
		consumer.WithInstancesTable("reception.consumer_instances"),
		consumer.WithAssignmentsTable("reception.consumer_assignments"),
		consumer.WithCheckpointsTable("reception.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("reception.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(cfg.PollInterval),
		consumer.WithBatchSize(cfg.ConsumerBatchSize),
		consumer.WithLogger(store.NoOpLogger{}),
	)

	return &messagingRuntime{
		pubSub: pubSub,
		router: router,
		daemon: daemon,
	}, nil
}
