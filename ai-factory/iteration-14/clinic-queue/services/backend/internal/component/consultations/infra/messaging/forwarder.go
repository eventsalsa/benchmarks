package messaging

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewForwarder creates an isolated Watermill outbox forwarder relaying consultations.outbox
// to the target broker publisher without consumer retry, decryption, or DLQ middleware.
func NewForwarder(
	workerPool *pgxpool.Pool,
	brokerPub message.Publisher,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	sqlSub, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(workerPool),
		watermillsql.SubscriberConfig{
			SchemaAdapter:    NewOutboxSchema(),
			OffsetsAdapter:   NewOutboxOffsetsAdapter(),
			ConsumerGroup:    ForwarderConsumerGroup,
			PollInterval:     100 * time.Millisecond,
			ResendInterval:   500 * time.Millisecond,
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create consultations outbox sql subscriber: %w", err)
	}
	return forwarder.NewForwarder(
		sqlSub,
		brokerPub,
		logger,
		forwarder.Config{
			ForwarderTopic: ForwarderTopic,
		},
	)
}
