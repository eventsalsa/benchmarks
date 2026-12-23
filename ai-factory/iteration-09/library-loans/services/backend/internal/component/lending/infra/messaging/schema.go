package messaging

import watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"

// outboxSchema pins the single unpartitioned outbox_messages table with BYTEA payloads
// and adapts metadata []byte arguments to text for pgx.QueryExecModeExec.
type outboxSchema struct {
	watermillsql.DefaultPostgreSQLSchema
}

func newOutboxSchema() outboxSchema {
	return outboxSchema{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return "outbox_messages" },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
		},
	}
}

func (s outboxSchema) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	q, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	// Each message contributes (uuid string, payload []byte, metadata []byte).
	for i := 2; i < len(q.Args); i += 3 {
		if b, ok := q.Args[i].([]byte); ok {
			q.Args[i] = string(b)
		}
	}
	return q, nil
}

func newOutboxOffsets() watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return "outbox_offsets" },
	}
}
