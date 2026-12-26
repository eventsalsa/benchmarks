package messaging

import (
	"github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/message"
)

const (
	OutboxTable          = "outbox_messages"
	OutboxOffsetsTable   = "outbox_offsets"
	OutboxForwarderTopic = "lending_outbox_forwarder_topic"
	OutboxConsumerGroup  = "lending.outbox_forwarder"
)

// OutboxSchema adapts watermill-sql/v4 DefaultPostgreSQLSchema to use
// outbox_messages with BYTEA payload and text-encoded metadata arguments
// compatible with pgx.QueryExecModeExec.
type OutboxSchema struct {
	sql.DefaultPostgreSQLSchema
}

func NewOutboxSchema() OutboxSchema {
	return OutboxSchema{
		DefaultPostgreSQLSchema: sql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(_ string) string { return OutboxTable },
			GeneratePayloadType:       func(_ string) string { return "BYTEA" },
		},
	}
}

func (s OutboxSchema) InsertQuery(params sql.InsertQueryParams) (sql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return q, err
	}
	// Under pgx.QueryExecModeExec, []byte encodes as bytea which PostgreSQL
	// rejects for JSON columns. Convert metadata args (every 3rd arg starting
	// at index 2: uuid, payload, metadata) to string.
	for i := 2; i < len(q.Args); i += 3 {
		if b, ok := q.Args[i].([]byte); ok {
			q.Args[i] = string(b)
		}
	}
	return q, nil
}

func NewOffsetsAdapter() sql.OffsetsAdapter {
	return sql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(_ string) string { return OutboxOffsetsTable },
	}
}

// Verify interface compliance at compile time.
var _ sql.SchemaAdapter = OutboxSchema{}
var _ message.Publisher = (*sql.Publisher)(nil)
