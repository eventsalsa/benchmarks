package messaging

import (
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ForwarderConsumerGroup is the offset-table consumer group for the outbox relay.
const ForwarderConsumerGroup = "lending_outbox_forwarder"

// NewForwarder builds the SQL outbox subscriber and forwarder handler mounted
// on the shared router.
func NewForwarder(
	pool *pgxpool.Pool,
	broker message.Publisher,
	router *message.Router,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	ackDeadline := 10 * time.Second
	subscriber, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    ForwarderConsumerGroup,
			AckDeadline:      &ackDeadline,
			PollInterval:     20 * time.Millisecond,
			ResendInterval:   50 * time.Millisecond,
			RetryInterval:    200 * time.Millisecond,
			SchemaAdapter:    NewSingleTableSchema(),
			OffsetsAdapter:   watermillsql.DefaultPostgreSQLOffsetsAdapter{},
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, err
	}
	return forwarder.NewForwarder(subscriber, broker, logger, forwarder.Config{
		ForwarderTopic: ForwarderTopic,
		HandlerName:    "outbox_forwarder",
		Router:         router,
		CloseTimeout:   5 * time.Second,
	})
}
