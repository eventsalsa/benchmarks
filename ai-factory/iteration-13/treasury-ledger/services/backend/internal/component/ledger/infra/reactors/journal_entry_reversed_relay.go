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

// JournalEntryReversedRelay relays committed ReversalJournalEntryPosted domain
// events directly from the ledger event store onto NATS JetStream as
// ledger.integration.journal_entry_reversed.v1.
type JournalEntryReversedRelay struct {
	pool  *pgxpool.Pool
	codec *persistence.EventCodec
	pub   messaging.JournalEntryReversedPublisher
}

var _ consumer.Reactor = (*JournalEntryReversedRelay)(nil)

// NewJournalEntryReversedRelay constructs a JournalEntryReversedRelay.
func NewJournalEntryReversedRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	pub messaging.JournalEntryReversedPublisher,
) (*JournalEntryReversedRelay, error) {
	if pool == nil || codec == nil || pub == nil {
		return nil, fmt.Errorf("JournalEntryReversedRelay: all dependencies must be non-nil")
	}
	return &JournalEntryReversedRelay{
		pool:  pool,
		codec: codec,
		pub:   pub,
	}, nil
}

// Name returns the consumer handler name.
func (*JournalEntryReversedRelay) Name() string { return "JournalEntryReversedRelay" }

// React decodes ReversalJournalEntryPosted and publishes the cross-context integration contract.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (r *JournalEntryReversedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode ReversalJournalEntryPosted %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}
	ev, ok := decoded[0].(eventsv1.ReversalJournalEntryPosted)
	if !ok {
		return nil
	}
	return r.pub.PublishJournalEntryReversed(ctx, pe.EventID.String(), ev, pe.TraceID.String, pe.EventID.String())
}
