package messaging

import (
	"github.com/ThreeDotsLabs/watermill"
	wmsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewTxOutboxPublisher creates a forwarder-wrapped publisher bound to an active transaction.
func NewTxOutboxPublisher(tx pgx.Tx, logger watermill.LoggerAdapter) (message.Publisher, error) {
	publisher, err := wmsql.NewPublisher(wmsql.TxFromPgx(tx), wmsql.PublisherConfig{
		SchemaAdapter:        OutboxSchemaAdapter(),
		AutoInitializeSchema: false,
	}, logger)
	if err != nil {
		return nil, err
	}
	return forwarder.NewPublisher(publisher, forwarder.PublisherConfig{
		ForwarderTopic: OutboxForwarderTopic,
	}), nil
}

// NewTopicPublisher creates a PostgreSQL-backed publisher for versioned topic queues.
func NewTopicPublisher(pool *pgxpool.Pool, schema string, logger watermill.LoggerAdapter) (message.Publisher, error) {
	return wmsql.NewPublisher(wmsql.BeginnerFromPgx(pool), wmsql.PublisherConfig{
		SchemaAdapter:        TopicSchemaAdapter(schema),
		AutoInitializeSchema: false,
	}, logger)
}
