package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/messaging"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
)

// JournalEntryPostedRelay relays committed JournalEntryPosted domain events
// directly from the ledger event store onto NATS JetStream as
// ledger.integration.journal_entry_posted.v1.
type JournalEntryPostedRelay struct {
	pool  *pgxpool.Pool
	codec *persistence.EventCodec
	pub   messaging.JournalEntryPostedPublisher
}

var _ consumer.Reactor = (*JournalEntryPostedRelay)(nil)

// NewJournalEntryPostedRelay constructs a JournalEntryPostedRelay.
func NewJournalEntryPostedRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	pub messaging.JournalEntryPostedPublisher,
) (*JournalEntryPostedRelay, error) {
	if pool == nil || codec == nil || pub == nil {
		return nil, fmt.Errorf("JournalEntryPostedRelay: all dependencies must be non-nil")
	}
	return &JournalEntryPostedRelay{
		pool:  pool,
		codec: codec,
		pub:   pub,
	}, nil
}

// Name returns the consumer handler name.
func (*JournalEntryPostedRelay) Name() string { return "JournalEntryPostedRelay" }

// React decodes JournalEntryPosted and publishes the cross-context integration contract.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (r *JournalEntryPostedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode JournalEntryPosted %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}
	ev, ok := decoded[0].(eventsv1.JournalEntryPosted)
	if !ok {
		return nil
	}
	return r.pub.PublishJournalEntryPosted(ctx, pe.EventID.String(), ev, pe.TraceID.String, pe.EventID.String())
}
