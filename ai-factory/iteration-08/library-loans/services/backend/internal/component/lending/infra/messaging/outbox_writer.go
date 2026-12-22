package messaging

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
)

// OutboxWriter inserts forwarder-wrapped messages into outbox_messages inside tx.
type OutboxWriter struct {
	logger         watermill.LoggerAdapter
	schema         watermillsql.SchemaAdapter
	forwarderTopic string
}

// NewOutboxWriter creates an OutboxWriter for the given forwarder topic.
func NewOutboxWriter(
	logger watermill.LoggerAdapter,
	schema watermillsql.SchemaAdapter,
	forwarderTopic string,
) *OutboxWriter {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &OutboxWriter{
		logger:         logger,
		schema:         schema,
		forwarderTopic: forwarderTopic,
	}
}

// Write publishes msg through the forwarder-enveloping SQL publisher using tx.
func (w *OutboxWriter) Write(ctx context.Context, tx pgx.Tx, msg persistence.OutboxMessage) error {
	sqlPublisher, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{
			SchemaAdapter:        w.schema,
			AutoInitializeSchema: false,
		},
		w.logger,
	)
	if err != nil {
		return fmt.Errorf("create sql outbox publisher: %w", err)
	}
	forwarderPublisher := forwarder.NewPublisher(sqlPublisher, forwarder.PublisherConfig{
		ForwarderTopic: w.forwarderTopic,
	})
	watermillMsg := message.NewMessageWithContext(ctx, msg.UUID, msg.Payload)
	watermillMsg.Metadata = message.Metadata(msg.Metadata)
	if err := forwarderPublisher.Publish(msg.Topic, watermillMsg); err != nil {
		return fmt.Errorf("publish outbox message %s: %w", msg.Topic, err)
	}
	return nil
}
