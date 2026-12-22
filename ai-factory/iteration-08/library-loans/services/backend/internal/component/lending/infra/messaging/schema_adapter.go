package messaging

import (
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
)

const (
	messagesTable = "outbox_messages"
	offsetsTable  = "outbox_offsets"
)

// OutboxSchemaAdapter adapts watermill-sql PostgreSQL inserts for the single BYTEA outbox table.
type OutboxSchemaAdapter struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewOutboxSchemaAdapter creates the BYTEA outbox schema adapter.
func NewOutboxSchemaAdapter() OutboxSchemaAdapter {
	return OutboxSchemaAdapter{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return messagesTable },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
			SubscribeBatchSize:        1,
		},
	}
}

// InsertQuery converts JSON metadata []byte arguments to text for QueryExecModeExec.
func (s OutboxSchemaAdapter) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	query, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	args := make([]any, len(query.Args))
	copy(args, query.Args)
	for i := 2; i < len(args); i += 3 {
		if metadata, ok := args[i].([]byte); ok {
			args[i] = string(metadata)
		}
	}
	return watermillsql.Query{Query: query.Query, Args: args}, nil
}
