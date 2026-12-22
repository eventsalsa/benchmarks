package messaging

import watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"

// OutboxSchemaAdapter pins the unpartitioned BYTEA outbox table and adapts
// metadata []byte arguments to text so pgx.QueryExecModeExec accepts them on
// the JSON metadata column.
type OutboxSchemaAdapter struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewOutboxSchemaAdapter constructs the payouts outbox schema adapter.
func NewOutboxSchemaAdapter() OutboxSchemaAdapter {
	return OutboxSchemaAdapter{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return OutboxMessagesTable },
			GeneratePayloadType:       func(string) string { return "BYTEA" },
		},
	}
}

// InsertQuery adapts metadata arguments from []byte to string for pgx.QueryExecModeExec.
func (a OutboxSchemaAdapter) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	q, err := a.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	args := make([]any, len(q.Args))
	copy(args, q.Args)
	for i := 2; i < len(args); i += 3 {
		raw, ok := args[i].([]byte)
		if !ok {
			continue
		}
		args[i] = string(raw)
	}
	q.Args = args
	return q, nil
}

// NewOutboxOffsetsAdapter pins the shared outbox offsets table.
func NewOutboxOffsetsAdapter() watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return OutboxOffsetsTable },
	}
}
