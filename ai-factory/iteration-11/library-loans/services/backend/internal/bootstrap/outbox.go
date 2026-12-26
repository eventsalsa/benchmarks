package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
)

const (
	OutboxTopic            = "outbox_messages"
	OutboxOffsetsTable     = "outbox_offsets"
	ForwarderConsumerGroup = "library_loans.outbox_forwarder"
)

// TextMetadataPostgreSQLSchema adapts metadata JSON parameters from []byte to string
// so pgx.QueryExecModeExec does not encode them as bytea against PostgreSQL JSON columns.
type TextMetadataPostgreSQLSchema struct {
	sql.DefaultPostgreSQLSchema
}

func (s TextMetadataPostgreSQLSchema) InsertQuery(params sql.InsertQueryParams) (sql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return q, err
	}
	for i, arg := range q.Args {
		// Convert raw JSON metadata bytes (every 3rd arg in watermill-sql insert: uuid, payload, metadata)
		// to string so PostgreSQL accepts it for JSON columns under QueryExecModeExec.
		if i%3 == 2 {
			if b, ok := arg.([]byte); ok {
				q.Args[i] = string(b)
			}
		}
	}
	return q, nil
}

func OutboxSchemaAdapter() TextMetadataPostgreSQLSchema {
	return TextMetadataPostgreSQLSchema{
		DefaultPostgreSQLSchema: sql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(_ string) string { return OutboxTopic },
			GeneratePayloadType:       func(_ string) string { return "BYTEA" },
			SubscribeBatchSize:        25,
		},
	}
}

func OutboxOffsetsAdapter() sql.DefaultPostgreSQLOffsetsAdapter {
	return sql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(_ string) string { return OutboxOffsetsTable },
	}
}

func PublishOutbox(logger watermill.LoggerAdapter) func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error {
	return func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error {
		body, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal outbox payload for %s: %w", topic, err)
		}
		pub, err := sql.NewPublisher(sql.TxFromPgx(tx), sql.PublisherConfig{
			SchemaAdapter:        OutboxSchemaAdapter(),
			AutoInitializeSchema: false,
		}, logger)
		if err != nil {
			return fmt.Errorf("new sql publisher: %w", err)
		}
		fwdPub := forwarder.NewPublisher(pub, forwarder.PublisherConfig{
			ForwarderTopic: OutboxTopic,
		})

		msg := message.NewMessage(watermill.NewUUID(), body)
		msg.Metadata.Set(messaging.MetaKind, string(messaging.KindEvent))
		msg.Metadata.Set(messaging.MetaScope, string(messaging.ScopeContract))
		msg.Metadata.Set(messaging.MetaType, msgType)
		msg.Metadata.Set(messaging.MetaBC, bc)
		msg.Metadata.Set(messaging.MetaContentType, string(messaging.ContentTypeJSON))
		msg.Metadata.Set(messaging.MetaEncryption, string(messaging.EncryptionNone))
		msg.Metadata.Set(messaging.MetaEventID, eventID)
		if tid := cqrs.TraceIDFromContext(ctx); tid != "" {
			msg.Metadata.Set(messaging.MetaTraceID, tid)
		}
		if cid := cqrs.CausationIDFromContext(ctx); cid != "" {
			msg.Metadata.Set(messaging.MetaCausationID, cid)
		}
		return fwdPub.Publish(topic, msg)
	}
}
