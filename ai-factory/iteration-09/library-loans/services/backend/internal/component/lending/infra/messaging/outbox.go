package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	domaineventv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"example.com/library-lending/backend/internal/component/lending/infra/reactors"
	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const ForwarderTopic = "lending.outbox"

// EventID derives a stable identifier for a domain event so outbox metadata and traces correlate.
func EventID(event domaineventv1.Event) string {
	name := domaineventv1.Name(event)
	payload, err := json.Marshal(event)
	if err != nil {
		return uuid.NewString()
	}
	key := append([]byte(name+":"), payload...)
	return uuid.NewSHA1(uuid.NameSpaceOID, key).String()
}

// Outbox enqueues encoded domain events and integration contracts in the caller's transaction.
type Outbox struct {
	logger  watermill.LoggerAdapter
	encoder *reactors.Encoder
	schema  outboxSchema
}

func NewOutbox(logger watermill.LoggerAdapter, encoder *reactors.Encoder) *Outbox {
	return &Outbox{
		logger:  logger,
		encoder: encoder,
		schema:  newOutboxSchema(),
	}
}

func (o *Outbox) EnqueueEvents(ctx context.Context, tx pgx.Tx, events []domaineventv1.Event) error {
	type pendingMessage struct {
		topic string
		msg   *message.Message
	}
	var pending []pendingMessage
	traceID := cqrs.TraceIDFromContext(ctx)
	causationID := cqrs.CommandIDFromContext(ctx)
	if causationID == "" {
		causationID = cqrs.CausationIDFromContext(ctx)
	}
	for _, event := range events {
		encoded, err := o.encoder.Encode(event)
		if err != nil {
			return err
		}
		if len(encoded) == 0 {
			continue
		}
		eventID := EventID(event)
		for _, item := range encoded {
			msg := message.NewMessage(uuid.NewString(), item.Payload)
			if msg.Metadata == nil {
				msg.Metadata = make(message.Metadata)
			}
			env := messaging.Envelope{
				Kind:        messaging.KindEvent,
				Scope:       item.Scope,
				Type:        item.Type,
				BC:          reactors.BC,
				ContentType: item.ContentType,
				TraceID:     traceID,
				CausationID: causationID,
				EventID:     eventID,
				Encryption:  messaging.EncryptionNone,
			}
			if err := env.ApplyToMap(msg.Metadata); err != nil {
				return fmt.Errorf("apply outbox metadata: %w", err)
			}
			pending = append(pending, pendingMessage{topic: item.Topic, msg: msg})
		}
	}
	if len(pending) == 0 {
		return nil
	}
	sqlPub, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{SchemaAdapter: o.schema, AutoInitializeSchema: false},
		o.logger,
	)
	if err != nil {
		return fmt.Errorf("create SQL outbox publisher: %w", err)
	}
	pub := forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{ForwarderTopic: ForwarderTopic})
	for _, item := range pending {
		if err := pub.Publish(item.topic, item.msg); err != nil {
			return fmt.Errorf("publish outbox message to %s: %w", item.topic, err)
		}
	}
	return nil
}
