package msgkit

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
)

// TextMetadataSchema adapts watermill-sql DefaultPostgreSQLSchema for pgx.QueryExecModeExec
// by converting marshaled JSON metadata []byte arguments to string and keeping payload BYTEA.
type TextMetadataSchema struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewOutboxSchema builds a schema-qualified BYTEA outbox adapter for a bounded context.
func NewOutboxSchema(messagesTable string) TextMetadataSchema {
	return TextMetadataSchema{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return messagesTable },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
		},
	}
}

// InsertQuery converts marshaled metadata []byte arguments to string for pgx.QueryExecModeExec.
func (s TextMetadataSchema) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	for i := 2; i < len(q.Args); i += 3 {
		if b, ok := q.Args[i].([]byte); ok {
			q.Args[i] = string(b)
		}
	}
	return q, nil
}

// NewOffsetsAdapter returns a schema-qualified watermill-sql offsets adapter.
func NewOffsetsAdapter(offsetsTable string) watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return offsetsTable },
	}
}

// NewTxOutboxPublisher returns a transactional forwarder publisher bound to tx.
func NewTxOutboxPublisher(
	tx pgx.Tx,
	messagesTable string,
	forwarderTopic string,
	logger watermill.LoggerAdapter,
) (message.Publisher, error) {
	sqlPub, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{
			SchemaAdapter:        NewOutboxSchema(messagesTable),
			AutoInitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create sql outbox publisher (%s): %w", messagesTable, err)
	}
	return forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{
		ForwarderTopic: forwarderTopic,
	}), nil
}

// SourceVersionHeader carries the producer aggregate's strictly monotonic version
// for causal ordering in downstream consumers without mutating .proto schemas.
const SourceVersionHeader = "source_version"

// PublishEnvelope stamps canonical eventsalsa messaging metadata and publishes payload.
func PublishEnvelope(
	ctx context.Context,
	pub message.Publisher,
	topic, msgUUID string,
	env messaging.Envelope,
	payload []byte,
	extraHeaders ...map[string]string,
) error {
	msg := message.NewMessage(msgUUID, payload)
	msg.SetContext(context.WithoutCancel(ctx))
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return fmt.Errorf("apply messaging envelope: %w", err)
	}
	for _, hdrs := range extraHeaders {
		for k, v := range hdrs {
			msg.Metadata.Set(k, v)
		}
	}
	return pub.Publish(topic, msg)
}
