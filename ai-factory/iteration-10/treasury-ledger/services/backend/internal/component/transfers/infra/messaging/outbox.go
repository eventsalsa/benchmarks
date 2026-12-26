package messaging

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillsql "github.com/ThreeDotsLabs/watermill-sql/v4/pkg/sql"
	"github.com/ThreeDotsLabs/watermill/components/forwarder"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	OutboxMessagesTable = "infrastructure.outbox_messages"
	OutboxOffsetsTable  = "infrastructure.outbox_offsets"
	OutboxForwardTopic  = "transfers.outbox.forward"
	OutboxConsumerGroup = "transfers.outbox_forwarder"
)

// NotifySettlementCommandPayload is the non-PII command payload written to the transactional
// outbox atomically alongside TransferSettledV1 and TransferSettledV2.
type NotifySettlementCommandPayload struct {
	TransferID   string    `json:"transfer_id"`
	DispatchedAt time.Time `json:"dispatched_at"`
}

// OutboxSchemaAdapter pins watermill-sql/v4 to infrastructure.outbox_messages with BYTEA payload
// and adapts JSON metadata arguments to text so pgx.QueryExecModeExec works cleanly.
type OutboxSchemaAdapter struct {
	watermillsql.DefaultPostgreSQLSchema
}

func NewOutboxSchemaAdapter() OutboxSchemaAdapter {
	return OutboxSchemaAdapter{
		DefaultPostgreSQLSchema: watermillsql.DefaultPostgreSQLSchema{
			GenerateMessagesTableName: func(_ string) string { return OutboxMessagesTable },
			GeneratePayloadType:       func(_ string) string { return "BYTEA" },
		},
	}
}

func (a OutboxSchemaAdapter) InsertQuery(params watermillsql.InsertQueryParams) (watermillsql.Query, error) {
	q, err := a.DefaultPostgreSQLSchema.InsertQuery(params)
	if err != nil {
		return q, err
	}
	// Adapt metadata []byte arguments (uuid, payload, metadata) to text for QueryExecModeExec + JSON columns.
	adapted := make([]any, len(q.Args))
	for i, arg := range q.Args {
		if i%3 == 2 {
			if b, ok := arg.([]byte); ok {
				adapted[i] = string(b)
				continue
			}
		}
		adapted[i] = arg
	}
	q.Args = adapted
	return q, nil
}

func NewOutboxOffsetsAdapter() watermillsql.DefaultPostgreSQLOffsetsAdapter {
	return watermillsql.DefaultPostgreSQLOffsetsAdapter{
		GenerateMessagesOffsetsTableName: func(_ string) string { return OutboxOffsetsTable },
	}
}

// NewTxOutboxPublisher wraps a pgx.Tx in a watermill-sql/v4 forwarder publisher so
// outbox rows commit atomically with the caller's PostgreSQL transaction.
func NewTxOutboxPublisher(tx pgx.Tx, logger watermill.LoggerAdapter) (message.Publisher, error) {
	sqlPub, err := watermillsql.NewPublisher(
		watermillsql.TxFromPgx(tx),
		watermillsql.PublisherConfig{
			SchemaAdapter:        NewOutboxSchemaAdapter(),
			AutoInitializeSchema: false,
		},
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("create sql outbox publisher: %w", err)
	}
	return forwarder.NewPublisher(sqlPub, forwarder.PublisherConfig{
		ForwarderTopic: OutboxForwardTopic,
	}), nil
}

// NewOutboxSubscriber creates a watermill-sql/v4 subscriber tailing infrastructure.outbox_messages.
func NewOutboxSubscriber(pool *pgxpool.Pool, logger watermill.LoggerAdapter) (message.Subscriber, error) {
	return watermillsql.NewSubscriber(
		watermillsql.BeginnerFromPgx(pool),
		watermillsql.SubscriberConfig{
			SchemaAdapter:    NewOutboxSchemaAdapter(),
			OffsetsAdapter:   NewOutboxOffsetsAdapter(),
			ConsumerGroup:    OutboxConsumerGroup,
			InitializeSchema: false,
		},
		logger,
	)
}

// NewOutboxForwarder creates a dedicated forwarder relaying infrastructure.outbox_messages rows
// onto the destination Watermill publisher (NATS JetStream).
func NewOutboxForwarder(sub message.Subscriber, pub message.Publisher, logger watermill.LoggerAdapter) (*forwarder.Forwarder, error) {
	return forwarder.NewForwarder(sub, pub, logger, forwarder.Config{
		ForwarderTopic: OutboxForwardTopic,
	})
}
