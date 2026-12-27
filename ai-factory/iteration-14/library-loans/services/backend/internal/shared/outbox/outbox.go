package outbox

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
)

// TextMetadataSchema stores payloads as BYTEA and converts metadata []byte args to string
// so pgx.QueryExecModeExec writes valid JSON text without binary encoding errors.
type TextMetadataSchema struct {
	sql.DefaultPostgreSQLSchema
}

// NewOutboxSchema returns a TextMetadataSchema bound to the given schema-qualified table.
func NewOutboxSchema(table string) TextMetadataSchema {
	return TextMetadataSchema{
		DefaultPostgreSQLSchema: sql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return table },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
		},
	}
}

// InsertQuery adapts metadata arguments from []byte to string for pgx text encoding.
func (s TextMetadataSchema) InsertQuery(params sql.InsertQueryParams) (sql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return sql.Query{}, err
	}
	for i := 2; i < len(q.Args); i += 3 {
		if b, ok := q.Args[i].([]byte); ok {
			q.Args[i] = string(b)
		}
	}
	return q, nil
}

// NewOffsetAdapter returns a DefaultPostgreSQLOffsetsAdapter bound to the given schema-qualified table.
func NewOffsetAdapter(offsetsTable string) sql.DefaultPostgreSQLOffsetsAdapter {
	return sql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return offsetsTable },
	}
}

// Publisher abstracts publishing an outbound integration message inside an existing pgx.Tx.
// Keeping this interface allows integration tests to wrap the real outbox seam with choreo trace.
type Publisher interface {
	Publish(ctx context.Context, tx pgx.Tx, topic string, msg *message.Message, bc, aclName string) error
}

// SQLPublisher writes Watermill messages to a bounded context's transactional SQL outbox
// wrapped with Watermill's forwarder envelope so forwarders relay opaque payloads.
type SQLPublisher struct {
	outboxTopic string
	schema      TextMetadataSchema
	logger      watermill.LoggerAdapter
}

// NewSQLPublisher constructs a SQLPublisher targeting outboxTable (e.g., "patrons.outbox").
func NewSQLPublisher(outboxTable, outboxTopic string, logger watermill.LoggerAdapter) *SQLPublisher {
	if logger == nil {
		logger = watermill.NopLogger{}
	}
	return &SQLPublisher{
		outboxTopic: outboxTopic,
		schema:      NewOutboxSchema(outboxTable),
		logger:      logger,
	}
}

// Publish writes msg to the SQL outbox inside tx targeting the given destination topic.
func (p *SQLPublisher) Publish(ctx context.Context, tx pgx.Tx, topic string, msg *message.Message, _, _ string) error {
	sqlPub, err := sql.NewPublisher(
		sql.TxFromPgx(tx),
		sql.PublisherConfig{
			SchemaAdapter:        p.schema,
			AutoInitializeSchema: false,
		},
		p.logger,
	)
	if err != nil {
		return fmt.Errorf("create sql outbox publisher: %w", err)
	}
	fwdPub := forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{
		ForwarderTopic: p.outboxTopic,
	})
	msg.SetContext(context.WithoutCancel(ctx))
	return fwdPub.Publish(topic, msg)
}

// BuildMessage creates a Watermill message stamped with canonical eventsalsa envelope metadata.
func BuildMessage(msgUUID string, env messaging.Envelope, payload []byte) (*message.Message, error) {
	msg := message.NewMessage(msgUUID, payload)
	if err := env.ApplyToMap(msg.Metadata); err != nil {
		return nil, fmt.Errorf("apply canonical envelope metadata: %w", err)
	}
	return msg, nil
}
