package bootstrap

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
)

const (
	insertExpensesDeadLetterSQL = `
		INSERT INTO expenses.consumer_dead_letters (
			handler_name, event_id, stream_type, stream_id, stream_version, event_type, error
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	insertPayoutsDeadLetterSQL = `
		INSERT INTO payouts.consumer_dead_letters (
			handler_name, event_id, stream_type, stream_id, stream_version, event_type, error
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
)

func newPoisonHandler(pool *pgxpool.Pool, insertSQL string) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		causeText := ""
		if cause != nil {
			causeText = cause.Error()
		}
		for i := range events {
			pe := events[i]
			if _, err := pool.Exec(ctx, insertSQL,
				handlerName,
				pe.EventID.String(),
				pe.StreamType,
				pe.StreamID,
				pe.StreamVersion,
				pe.EventType,
				causeText,
			); err != nil {
				return fmt.Errorf("bootstrap: record dead letter: %w", err)
			}
		}
		return nil
	}
}
