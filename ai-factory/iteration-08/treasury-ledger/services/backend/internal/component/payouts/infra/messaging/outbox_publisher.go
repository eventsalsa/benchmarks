package messaging

import (
	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewTxOutboxPublisher builds a forwarder-wrapped watermill-sql publisher bound to tx.
func NewTxOutboxPublisher(tx pgx.Tx, logger watermill.LoggerAdapter) (message.Publisher, error) {
	sqlPublisher, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{
			SchemaAdapter:        NewOutboxSchemaAdapter(),
			AutoInitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, err
	}
	return forwarder.NewPublisher(sqlPublisher, forwarder.PublisherConfig{
		ForwarderTopic: OutboxForwarderTopic,
	}), nil
}

// NewOutboxForwarder builds the forwarder relaying public.outbox_messages onto broker topics.
func NewOutboxForwarder(
	pool *pgxpool.Pool,
	brokerPublisher message.Publisher,
	logger watermill.LoggerAdapter,
	middlewares []message.HandlerMiddleware,
) (*forwarder.Forwarder, error) {
	subscriber, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    OutboxConsumerGroup,
			SchemaAdapter:    NewOutboxSchemaAdapter(),
			OffsetsAdapter:   NewOutboxOffsetsAdapter(),
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, err
	}
	return forwarder.NewForwarder(subscriber, brokerPublisher, logger, forwarder.Config{
		ForwarderTopic: OutboxForwarderTopic,
		HandlerName:    OutboxForwarderHandlerName,
		Middlewares:    middlewares,
	})
}
