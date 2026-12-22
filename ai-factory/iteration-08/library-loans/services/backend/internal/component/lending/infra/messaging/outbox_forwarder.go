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

// OutboxForwarderConfig configures the SQL outbox forwarder.
type OutboxForwarderConfig struct {
	Pool           *pgxpool.Pool
	PublisherOut   message.Publisher
	Logger         watermill.LoggerAdapter
	Schema         watermillsql.SchemaAdapter
	Offsets        watermillsql.OffsetsAdapter
	ForwarderTopic string
	ConsumerGroup  string
	PollInterval   time.Duration
	HandlerName    string
	CloseTimeout   time.Duration
}

// NewOutboxForwarder creates a forwarder relaying outbox_messages rows to the broker.
func NewOutboxForwarder(cfg OutboxForwarderConfig) (*forwarder.Forwarder, error) {
	if cfg.Pool == nil {
		return nil, fmt.Errorf("outbox forwarder pool is required")
	}
	if cfg.PublisherOut == nil {
		return nil, fmt.Errorf("outbox forwarder publisher is required")
	}
	logger := cfg.Logger
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	pollInterval := cfg.PollInterval
	if pollInterval <= 0 {
		pollInterval = 100 * time.Millisecond
	}
	resendInterval := 100 * time.Millisecond
	consumerGroup := cfg.ConsumerGroup
	if consumerGroup == "" {
		consumerGroup = "lending.outbox_forwarder"
	}
	subscriber, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(cfg.Pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    consumerGroup,
			PollInterval:     pollInterval,
			ResendInterval:   resendInterval,
			RetryInterval:    200 * time.Millisecond,
			SchemaAdapter:    cfg.Schema,
			OffsetsAdapter:   cfg.Offsets,
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox sql subscriber: %w", err)
	}
	handlerName := cfg.HandlerName
	if handlerName == "" {
		handlerName = "lending.outbox.forwarder"
	}
	closeTimeout := cfg.CloseTimeout
	if closeTimeout <= 0 {
		closeTimeout = 5 * time.Second
	}
	fwd, err := forwarder.NewForwarder(
		subscriber,
		cfg.PublisherOut,
		logger,
		forwarder.Config{
			ForwarderTopic: cfg.ForwarderTopic,
			HandlerName:    handlerName,
			CloseTimeout:   closeTimeout,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}
	return fwd, nil
}
