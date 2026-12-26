package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	evcqrs "eventsalsa.dev/cqrs"
	evmsg "eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SQLOutboxWriter writes canonical Watermill messages inside the caller's
// pgx.Tx via forwarder.NewPublisher targeting OutboxForwarderTopic.
type SQLOutboxWriter struct {
	schema OutboxSchema
	logger watermill.LoggerAdapter
}

func NewSQLOutboxWriter(logger watermill.LoggerAdapter) *SQLOutboxWriter {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &SQLOutboxWriter{
		schema: NewOutboxSchema(),
		logger: logger,
	}
}

func (w *SQLOutboxWriter) Write(ctx context.Context, tx pgx.Tx, topic string, event any, msgType, scope, bc string) error {
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("marshal outbox event %s: %w", msgType, err)
	}
	sqlPub, err := sql.NewPublisher(
		sql.TxFromPgx(tx),
		sql.PublisherConfig{
			SchemaAdapter:        w.schema,
			AutoInitializeSchema: false,
		},
		w.logger,
	)
	if err != nil {
		return fmt.Errorf("create sql outbox publisher: %w", err)
	}
	fwdPub := forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{
		ForwarderTopic: OutboxForwarderTopic,
	})

	eventID := uuid.NewString()
	msg := message.NewMessage(eventID, payload)
	msg.SetContext(context.WithoutCancel(ctx))

	traceID := evcqrs.TraceIDFromContext(ctx)
	if traceID == "" {
		traceID = eventID
	}
	causationID := evcqrs.CommandIDFromContext(ctx)

	msg.Metadata.Set(evmsg.MetaKind, string(evmsg.KindEvent))
	msg.Metadata.Set(evmsg.MetaScope, scope)
	msg.Metadata.Set(evmsg.MetaType, msgType)
	msg.Metadata.Set(evmsg.MetaBC, bc)
	msg.Metadata.Set(evmsg.MetaContentType, string(evmsg.ContentTypeJSON))
	msg.Metadata.Set(evmsg.MetaEventID, eventID)
	msg.Metadata.Set(evmsg.MetaTraceID, traceID)
	if causationID != "" {
		msg.Metadata.Set(evmsg.MetaCausationID, causationID)
	}
	msg.Metadata.Set(evmsg.MetaEncryption, string(evmsg.EncryptionNone))

	if err := fwdPub.Publish(topic, msg); err != nil {
		return fmt.Errorf("publish outbox message to %s: %w", topic, err)
	}
	return nil
}
