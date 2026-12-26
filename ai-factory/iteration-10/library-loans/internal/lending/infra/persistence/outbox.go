package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// OutboxWriter writes an event/contract message to the transactional SQL outbox
// inside an existing pgx.Tx. Implemented in infra/messaging and injected via
// bootstrap so persistence never imports messaging.
type OutboxWriter interface {
	Write(ctx context.Context, tx pgx.Tx, topic string, event any, msgType, scope, bc string) error
}
