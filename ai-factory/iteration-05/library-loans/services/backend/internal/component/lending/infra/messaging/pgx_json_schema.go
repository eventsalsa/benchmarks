package messaging

import (
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
)

// PgxJSONSchema adapts watermill-sql's PostgreSQL schema so JSON payload and metadata
// arguments are sent as text under pgx.QueryExecModeExec instead of bytea.
type PgxJSONSchema struct {
	watermillsql.DefaultPostgreSQLSchema
}

// NewPgxJSONSchema constructs the pgx-compatible PostgreSQL schema adapter.
func NewPgxJSONSchema() PgxJSONSchema {
	return PgxJSONSchema{}
}

// InsertQuery converts byte-slice payload and metadata arguments into strings.
func (s PgxJSONSchema) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	query, err := s.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	for i := range query.Args {
		if raw, ok := query.Args[i].([]byte); ok {
			query.Args[i] = string(raw)
		}
	}
	return query, nil
}
