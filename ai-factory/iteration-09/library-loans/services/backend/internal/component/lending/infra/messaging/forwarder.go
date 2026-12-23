package messaging

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"
)

const OutboxConsumerGroup = "lending.outbox_forwarder"

// Forwarder relays committed SQL outbox rows onto the in-process broker.
type Forwarder struct {
	sub *watermillsql.Subscriber
	fw  *forwarder.Forwarder
}

func NewForwarder(pool *pgxpool.Pool, broker message.Publisher, logger watermill.LoggerAdapter) (*Forwarder, error) {
	ackDeadline := 5 * time.Second
	sub, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    OutboxConsumerGroup,
			AckDeadline:      &ackDeadline,
			PollInterval:     25 * time.Millisecond,
			ResendInterval:   100 * time.Millisecond,
			RetryInterval:    100 * time.Millisecond,
			SchemaAdapter:    newOutboxSchema(),
			OffsetsAdapter:   newOutboxOffsets(),
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create outbox subscriber: %w", err)
	}
	fw, err := forwarder.NewForwarder(sub, broker, logger, forwarder.Config{
		ForwarderTopic: ForwarderTopic,
		HandlerName:    "lending_outbox_forwarder",
		CloseTimeout:   5 * time.Second,
	})
	if err != nil {
		_ = sub.Close()
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}
	return &Forwarder{sub: sub, fw: fw}, nil
}

func (f *Forwarder) Run(ctx context.Context) error {
	return f.fw.Run(ctx)
}

func (f *Forwarder) Running() <-chan struct{} {
	return f.fw.Running()
}

func (f *Forwarder) Close() error {
	err := f.fw.Close()
	if subErr := f.sub.Close(); err == nil {
		err = subErr
	}
	return err
}
