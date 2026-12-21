package bootstrap

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	storepostgres "eventsalsa.dev/store/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/subscribers"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/infra/reactors"
)

const deadLetterTopic = "clinic-queue.dead-letter"

type messagingRuntime struct {
	broker *gochannel.GoChannel
	router *message.Router
	daemon *consumer.Daemon
}

func buildMessagingRuntime(
	pool *pgxpool.Pool,
	rawReceptionStore *storepostgres.Store,
	commandBus *command.Bus,
	options Options,
) (*messagingRuntime, error) {
	logger := watermill.NopLogger{}
	broker := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer:            1024,
		Persistent:                     true,
		BlockPublishUntilSubscriberAck: true,
		PreserveContext:                true,
	}, logger)

	var publisher message.Publisher = broker
	if options.publisherDecorator != nil {
		publisher = options.publisherDecorator(publisher)
	}

	registry := consumer.NewRegistry()
	patientCalledRelay := consumer.Reactor(reactors.NewPatientCalledRelay(publisher))
	if options.reactorDecorator != nil {
		patientCalledRelay = options.reactorDecorator("reception", patientCalledRelay)
	}
	if err := registry.AddReactor(
		patientCalledRelay,
		consumer.WithStartFromBeginning(),
		consumer.OnStreamTypes(streamTypePatient, streamTypeQueueEntry),
		consumer.OnEventTypes("PatientCalled"),
	); err != nil {
		return nil, err
	}
	patientErasedRelay := consumer.Reactor(reactors.NewPatientErasedRelay(publisher))
	if options.reactorDecorator != nil {
		patientErasedRelay = options.reactorDecorator("reception", patientErasedRelay)
	}
	if err := registry.AddReactor(
		patientErasedRelay,
		consumer.WithStartFromBeginning(),
		consumer.OnStreamTypes(streamTypePatient),
		consumer.OnEventTypes("PatientErased"),
	); err != nil {
		return nil, err
	}

	daemon := consumer.New(
		pool,
		rawReceptionStore,
		registry,
		consumer.WithInstancesTable("infrastructure.consumer_instances"),
		consumer.WithAssignmentsTable("infrastructure.consumer_assignments"),
		consumer.WithCheckpointsTable("infrastructure.consumer_checkpoints"),
		consumer.WithLeaderLeasesTable("infrastructure.consumer_leader_leases"),
		consumer.WithLeaderStrategy(consumer.LeaderStrategyLease),
		consumer.WithDispatcherStrategy(consumer.DispatcherStrategyPoll),
		consumer.WithPollInterval(20*time.Millisecond),
		consumer.WithDispatcherInterval(20*time.Millisecond),
		consumer.WithBatchPause(10*time.Millisecond),
		consumer.WithHeartbeatInterval(time.Second),
		consumer.WithHeartbeatTimeout(10*time.Second),
		consumer.WithRebalanceInterval(time.Second),
		consumer.WithBatchTimeout(10*time.Second),
		consumer.WithShutdownTimeout(5*time.Second),
	)

	var subscriber message.Subscriber = broker
	if options.subscriberDecorator != nil {
		subscriber = options.subscriberDecorator(subscriber)
	}

	router, err := message.NewRouter(message.RouterConfig{CloseTimeout: 5 * time.Second}, logger)
	if err != nil {
		return nil, err
	}
	poison, err := middleware.PoisonQueueWithFilter(broker, deadLetterTopic, func(err error) bool {
		return errors.Is(err, subscribers.ErrInvalidContract)
	})
	if err != nil {
		return nil, err
	}
	router.AddMiddleware(
		poison,
		middleware.Retry{
			MaxRetries:      5,
			InitialInterval: 10 * time.Millisecond,
			MaxInterval:     250 * time.Millisecond,
			Multiplier:      2,
			ShouldRetry: func(params middleware.RetryParams) bool {
				return !errors.Is(params.Err, subscribers.ErrInvalidContract) && !command.IsRejected(params.Err)
			},
			Logger: logger,
		}.Middleware,
		middleware.Recoverer,
	)
	inbound := subscribers.NewInboundSubscriber(commandBus, pool)
	inbound.Register(router, subscriber)

	return &messagingRuntime{
		broker: broker,
		router: router,
		daemon: daemon,
	}, nil
}

func startMessaging(ctx context.Context, runtime *messagingRuntime) error {
	go func() {
		_ = runtime.daemon.Start(ctx)
	}()
	readyCtx, readyCancel := context.WithTimeout(ctx, 20*time.Second)
	defer readyCancel()
	if err := runtime.daemon.WaitReady(readyCtx); err != nil {
		return err
	}
	routerErr := make(chan error, 1)
	go func() {
		routerErr <- runtime.router.Run(ctx)
	}()
	select {
	case <-runtime.router.Running():
		return nil
	case err := <-routerErr:
		return err
	case <-readyCtx.Done():
		return readyCtx.Err()
	}
}
