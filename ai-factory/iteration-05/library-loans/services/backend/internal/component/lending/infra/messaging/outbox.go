package messaging

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
	publiceventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/public/events/v1"
)

const (
	OutboxTopic         = "watermill_outbox"
	OutboxConsumerGroup = "lending_outbox_forwarder"
	outboxPollInterval  = 50 * time.Millisecond
)

// OutboxPublisher writes LoanReturned integration messages into the transactional SQL outbox.
type OutboxPublisher struct {
	schema watermillsql.SchemaAdapter
	logger watermill.LoggerAdapter
}

// NewOutboxPublisher constructs an outbox event sink using the pgx-compatible JSON schema.
func NewOutboxPublisher(logger watermill.LoggerAdapter) *OutboxPublisher {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &OutboxPublisher{
		schema: NewPgxJSONSchema(),
		logger: logger,
	}
}

// Publish inserts outbound LoanReturned messages into watermill-sql using tx.
func (p *OutboxPublisher) Publish(ctx context.Context, tx pgx.Tx, aggregateID string, events []domain.Event) error {
	msgs := make(message.Messages, 0, len(events))
	for _, event := range events {
		loanReturned, ok := event.(eventsv1.LoanReturned)
		if !ok {
			continue
		}
		msg, err := EncodeLoanReturned(ctx, loanReturned)
		if err != nil {
			return fmt.Errorf("encode LoanReturned for %q: %w", aggregateID, err)
		}
		msgs = append(msgs, msg)
	}
	if len(msgs) == 0 {
		return nil
	}

	sqlPublisher, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{SchemaAdapter: p.schema},
		p.logger,
	)
	if err != nil {
		return fmt.Errorf("create watermill-sql publisher: %w", err)
	}
	forwarderPublisher := forwarder.NewPublisher(sqlPublisher, forwarder.PublisherConfig{
		ForwarderTopic: OutboxTopic,
	})
	if err := forwarderPublisher.Publish(publiceventsv1.TopicLoanReturnedV1, msgs...); err != nil {
		return fmt.Errorf("publish LoanReturned to outbox: %w", err)
	}
	return nil
}

// NewOutboxForwarder builds the forwarder that relays watermill_outbox rows to targetPub.
func NewOutboxForwarder(
	pool *pgxpool.Pool,
	targetPub message.Publisher,
	logger watermill.LoggerAdapter,
) (*forwarder.Forwarder, error) {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	offsets := watermillsql.DefaultPostgreSQLOffsetsAdapter{}
	subscriber, err := watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			ConsumerGroup:    OutboxConsumerGroup,
			SchemaAdapter:    NewPgxJSONSchema(),
			OffsetsAdapter:   offsets,
			PollInterval:     outboxPollInterval,
			InitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create watermill-sql subscriber: %w", err)
	}
	fwd, err := forwarder.NewForwarder(subscriber, targetPub, logger, forwarder.Config{
		ForwarderTopic: OutboxTopic,
		HandlerName:    OutboxConsumerGroup,
		CloseTimeout:   5 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("create outbox forwarder: %w", err)
	}
	return fwd, nil
}
