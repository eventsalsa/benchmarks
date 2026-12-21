package messaging

import (
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
)

const outboxTable = `"watermill_outbox"`

// SingleTableSchema adapts watermill-sql's PostgreSQL schema to a shared
// watermill_outbox table and casts JSON payload/metadata args to text so
// pgx.QueryExecModeExec does not encode them as bytea.
type SingleTableSchema struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewSingleTableSchema returns the shared-table PostgreSQL schema adapter.
func NewSingleTableSchema() SingleTableSchema {
	return SingleTableSchema{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName:          func(string) string { return outboxTable },
			InitializeSchemaWithoutTransaction: true,
			SubscribeBatchSize:                 1,
		},
	}
}

// InsertQuery converts []byte payload/metadata arguments to text for JSON columns.
func (s SingleTableSchema) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	query, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return query, err
	}
	for i, arg := range query.Args {
		if raw, ok := arg.([]byte); ok {
			query.Args[i] = string(raw)
		}
	}
	return query, nil
}
