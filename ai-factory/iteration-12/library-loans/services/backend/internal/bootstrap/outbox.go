package bootstrap

import (
	"context"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	"github.com/ThreeDotsLabs/watermill"
	wmsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	OutboxTable       = "infrastructure.outbox_messages"
	OutboxOffsetTable = "infrastructure.outbox_offsets"
	OutboxTopic       = "infrastructure.outbox"
)

// ExecModePostgresSchema adapts watermill-sql/v4 DefaultPostgreSQLSchema so []byte metadata
// arguments are sent as text, avoiding PostgreSQL JSON/bytea mismatch under pgx.QueryExecModeExec.
type ExecModePostgresSchema struct {
	wmsql.DefaultPostgreSQLSchema
}

func (s ExecModePostgresSchema) InsertQuery(params wmsql.InsertQueryParams) (wmsql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return q, err
	}
	args := make([]any, len(q.Args))
	copy(args, q.Args)
	for i, arg := range args {
		if b, ok := arg.([]byte); ok && len(b) > 0 && b[0] == '{' {
			// Metadata column is JSON; payload column is BYTEA.
			// DefaultPostgreSQLSchema orders args as: uuid, payload, metadata, ...
			if i%3 == 2 {
				args[i] = string(b)
			}
		}
	}
	q.Args = args
	return q, nil
}

func NewOutboxSchemaAdapter() wmsql.SchemaAdapter {
	return ExecModePostgresSchema{
		DefaultPostgreSQLSchema: wmsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(_ string) string { return OutboxTable },
			GeneratePayloadType:       func(_ string) string { return "BYTEA" },
			SubscribeBatchSize:        50,
		},
	}
}

func NewOutboxOffsetsAdapter() wmsql.OffsetsAdapter {
	return wmsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(_ string) string { return OutboxOffsetTable },
	}
}

// SQLOutboxWriter publishes integration contract messages into infrastructure.outbox_messages
// inside the caller's active pgx.Tx using Watermill's forwarder envelope.
type SQLOutboxWriter struct {
	logger watermill.LoggerAdapter
}

func NewSQLOutboxWriter(logger watermill.LoggerAdapter) *SQLOutboxWriter {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &SQLOutboxWriter{logger: logger}
}

func (w *SQLOutboxWriter) PublishTx(ctx context.Context, tx pgx.Tx, topic, msgType, bc, eventID string, payload []byte) error {
	pub, err := wmsql.NewPublisher(
		wmsql.TxFromPgx(tx),
		wmsql.PublisherConfig{
			SchemaAdapter:        NewOutboxSchemaAdapter(),
			AutoInitializeSchema: false,
		},
		w.logger,
	)
	if err != nil {
		return fmt.Errorf("new outbox publisher: %w", err)
	}
	fwdPub := forwarder.NewPublisher(pub, forwarder.PublisherConfig{
		ForwarderTopic: OutboxTopic,
	})

	msg := message.NewMessage(uuid.NewString(), payload)
	msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
	msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
	msg.Metadata.Set(messaging.MetaType, msgType)
	msg.Metadata.Set(messaging.MetaBC, bc)
	msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeProtobuf))
	msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
	msg.Metadata.Set(messaging.MetaEventID, eventID)
	if obs, ok := cqrs.ObservabilityFromContext(ctx); ok {
		if obs.TraceID != "" {
			msg.Metadata.Set(messaging.MetaTraceID, obs.TraceID)
		}
		if obs.CausationID != "" {
			msg.Metadata.Set(messaging.MetaCausationID, obs.CausationID)
		}
	}

	return fwdPub.Publish(topic, msg)
}
