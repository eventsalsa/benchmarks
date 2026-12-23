package messaging

import (
	"time"

	wmsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
)

// OutboxSchemaAdapter returns the schema adapter pinned to the single outbox table.
func OutboxSchemaAdapter() wmsql.DefaultPostgreSQLSchema {
	return wmsql.DefaultPostgreSQLSchema{
		GenerateMessagesTableName: func(string) string { return OutboxTable },
		GeneratePayloadType:       func(string) string { return "BYTEA" },
		SubscribeBatchSize:        10,
	}
}

// OutboxOffsetsAdapter returns the offsets adapter pinned to the outbox offset table.
func OutboxOffsetsAdapter() wmsql.DefaultPostgreSQLOffsetsAdapter {
	return wmsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(string) string { return OutboxOffsetsTable },
	}
}

// TopicSchemaAdapter returns a schema adapter writing one table per topic in schema.
func TopicSchemaAdapter(schema string) wmsql.DefaultPostgreSQLSchema {
	return wmsql.DefaultPostgreSQLSchema{
		GenerateMessagesTableName: func(topic string) string { return MessagesTableName(schema, topic) },
		GeneratePayloadType:       func(string) string { return "BYTEA" },
		SubscribeBatchSize:        10,
	}
}

// TopicOffsetsAdapter returns a schema adapter for per-topic offset tables in schema.
func TopicOffsetsAdapter(schema string) wmsql.DefaultPostgreSQLOffsetsAdapter {
	return wmsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(topic string) string { return OffsetsTableName(schema, topic) },
	}
}

func durationPtr(d time.Duration) *time.Duration {
	return &d
}
