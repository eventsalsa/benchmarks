package messaging

import watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"

const (
	outboxTable  = "lending.watermill_outbox"
	offsetsTable = "lending.watermill_offsets_lending_outbox"
)

type JSONSchemaAdapter struct {
	watermillsql.DefaultPostgreSQLSchema
}

func NewJSONSchemaAdapter() JSONSchemaAdapter {
	return JSONSchemaAdapter{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(string) string { return outboxTable },
			GeneratePayloadType:       func(string) string { return "JSON" },
		},
	}
}

func (a JSONSchemaAdapter) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	query, err := a.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return watermillsql.Query{}, err
	}
	for i := 0; i < len(query.Args); i += 3 {
		if raw, ok := query.Args[i+1].([]byte); ok {
			query.Args[i+1] = string(raw)
		}
		if raw, ok := query.Args[i+2].([]byte); ok {
			query.Args[i+2] = string(raw)
		}
	}
	return query, nil
}

func NewOffsetsAdapter() watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return offsetsTable },
	}
}
