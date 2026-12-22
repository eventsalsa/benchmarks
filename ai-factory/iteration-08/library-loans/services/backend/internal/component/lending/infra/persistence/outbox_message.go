package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// OutboxMessage is a destination-topic message queued inside the aggregate transaction.
type OutboxMessage struct {
	Metadata map[string]string
	Topic    string
	UUID     string
	Payload  []byte
}

// OutboxWriter writes a message to the transactional SQL outbox using the active transaction.
type OutboxWriter interface {
	Write(ctx context.Context, tx pgx.Tx, msg OutboxMessage) error
}
