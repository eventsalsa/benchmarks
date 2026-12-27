package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/gateways"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// CustomerNotificationPolicy reacts independently to JournalEntryPosted and
// ReversalJournalEntryPosted by notifying NotificationService. Failures retry
// and dead-letter into ledger.dlq_entries without affecting the committed journal entry.
type CustomerNotificationPolicy struct {
	pool     *pgxpool.Pool
	codec    *persistence.EventCodec
	notifier gateways.NotificationService
}

var _ consumer.Reactor = (*CustomerNotificationPolicy)(nil)

// NewCustomerNotificationPolicy constructs a CustomerNotificationPolicy reactor.
func NewCustomerNotificationPolicy(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	notifier gateways.NotificationService,
) (*CustomerNotificationPolicy, error) {
	if pool == nil || codec == nil || notifier == nil {
		return nil, fmt.Errorf("CustomerNotificationPolicy: all dependencies must be non-nil")
	}
	return &CustomerNotificationPolicy{
		pool:     pool,
		codec:    codec,
		notifier: notifier,
	}, nil
}

// Name returns the consumer handler name.
func (*CustomerNotificationPolicy) Name() string { return "CustomerNotificationPolicy" }

// React decodes JournalEntryPosted or ReversalJournalEntryPosted and delivers
// the corresponding notification.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (p *CustomerNotificationPolicy) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := p.codec.Decode(ctx, p.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode journal entry event %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}
	var req domain.CustomerNotificationRequest
	switch ev := decoded[0].(type) {
	case eventsv1.JournalEntryPosted:
		req = domain.PlanCustomerNotification(ev)
	case eventsv1.ReversalJournalEntryPosted:
		req = domain.PlanReversalCustomerNotification(ev)
	default:
		return nil
	}
	return p.notifier.SendSettlementNotification(ctx, req)
}
