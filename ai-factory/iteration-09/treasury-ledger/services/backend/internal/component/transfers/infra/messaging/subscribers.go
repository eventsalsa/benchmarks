package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	wmsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewOutboxSubscriber creates the forwarder's subscriber over the outbox table.
func NewOutboxSubscriber(pool *pgxpool.Pool, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmsql.NewSubscriber(wmsql.BeginnerFromPgx(pool), wmsql.SubscriberConfig{
		ConsumerGroup:    OutboxConsumerGroup,
		SchemaAdapter:    OutboxSchemaAdapter(),
		OffsetsAdapter:   OutboxOffsetsAdapter(),
		InitializeSchema: false,
		PollInterval:     50 * time.Millisecond,
		ResendInterval:   100 * time.Millisecond,
		RetryInterval:    100 * time.Millisecond,
		AckDeadline:      durationPtr(30 * time.Second),
	}, logger)
}

// NewTopicSubscriber creates a PostgreSQL-backed subscriber for one topic queue.
func NewTopicSubscriber(pool *pgxpool.Pool, schema, topic, consumerGroup string, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return wmsql.NewSubscriber(wmsql.BeginnerFromPgx(pool), wmsql.SubscriberConfig{
		ConsumerGroup:    consumerGroup,
		SchemaAdapter:    TopicSchemaAdapter(schema),
		OffsetsAdapter:   TopicOffsetsAdapter(schema),
		InitializeSchema: false,
		PollInterval:     50 * time.Millisecond,
		ResendInterval:   100 * time.Millisecond,
		RetryInterval:    100 * time.Millisecond,
		AckDeadline:      durationPtr(30 * time.Second),
	}, logger)
}
