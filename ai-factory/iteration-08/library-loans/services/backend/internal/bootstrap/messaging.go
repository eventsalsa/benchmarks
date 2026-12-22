package bootstrap

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"

	lendingmessaging "example.com/library-loans/services/backend/internal/component/lending/infra/messaging"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/infra/subscribers"
	"example.com/library-loans/services/backend/internal/component/lending/public/events"
)

func newBroker(logger watermill.LoggerAdapter) *gochannel.GoChannel {
	return gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 1024,
	}, logger)
}

func newOutboxWriter(
	logger watermill.LoggerAdapter,
	schema lendingmessaging.OutboxSchemaAdapter,
	forwarderTopic string,
	decorator func(persistence.OutboxWriter) persistence.OutboxWriter,
) persistence.OutboxWriter {
	var writer persistence.OutboxWriter = lendingmessaging.NewOutboxWriter(logger, schema, forwarderTopic)
	if decorator != nil {
		writer = decorator(writer)
	}
	return writer
}

func newConsumerRouter(
	cfg Config,
	opts Options,
	logger watermill.LoggerAdapter,
	broker *gochannel.GoChannel,
	crypto *persistence.OutboxCrypto,
	commandBus *command.Bus,
) (*message.Router, error) {
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	handler, err := subscribers.NewLoanReturnedLateHandler(commandBus, clock)
	if err != nil {
		return nil, err
	}
	return lendingmessaging.NewRouter(lendingmessaging.RouterConfig{
		Logger:              logger,
		PoisonPublisher:     broker,
		Subscriber:          broker,
		HandlerFunc:         handler.Handle,
		Decryptor:           crypto,
		HandlerName:         "lending.loan_returned_late.subscriber",
		Topic:               events.LoanReturnedLateV1,
		PoisonTopic:         lendingmessaging.PoisonTopic,
		CloseTimeout:        5 * time.Second,
		ConsumerMiddlewares: append([]message.HandlerMiddleware(nil), opts.ConsumerMiddlewares...),
	})
}

func newOutboxForwarder(
	cfg Config,
	pool *pgxpool.Pool,
	broker *gochannel.GoChannel,
	logger watermill.LoggerAdapter,
	schema lendingmessaging.OutboxSchemaAdapter,
) (*forwarder.Forwarder, error) {
	return lendingmessaging.NewOutboxForwarder(lendingmessaging.OutboxForwarderConfig{
		Pool:           pool,
		PublisherOut:   broker,
		Logger:         logger,
		Schema:         schema,
		Offsets:        lendingmessaging.NewOutboxOffsetsAdapter(),
		ForwarderTopic: cfg.ForwarderTopic,
		ConsumerGroup:  "lending.outbox_forwarder",
		PollInterval:   cfg.ForwarderPollInterval,
		HandlerName:    "lending.outbox.forwarder",
		CloseTimeout:   5 * time.Second,
	})
}
