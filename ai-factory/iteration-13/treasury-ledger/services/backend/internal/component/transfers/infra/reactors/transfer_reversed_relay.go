package reactors

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/messaging"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
)

// TransferReversedRelay relays committed TransferReversed domain events directly
// from the transfers event store onto NATS JetStream as
// transfers.integration.transfer_reversed.v1.
type TransferReversedRelay struct {
	pool  *pgxpool.Pool
	codec *persistence.EventCodec
	pub   messaging.TransferReversedPublisher
}

var _ consumer.Reactor = (*TransferReversedRelay)(nil)

// NewTransferReversedRelay constructs a TransferReversedRelay.
func NewTransferReversedRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	pub messaging.TransferReversedPublisher,
) (*TransferReversedRelay, error) {
	if pool == nil || codec == nil || pub == nil {
		return nil, fmt.Errorf("TransferReversedRelay: all dependencies must be non-nil")
	}
	return &TransferReversedRelay{
		pool:  pool,
		codec: codec,
		pub:   pub,
	}, nil
}

// Name returns the consumer handler name.
func (*TransferReversedRelay) Name() string { return "TransferReversedRelay" }

// React decodes TransferReversed and publishes the cross-context integration contract.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (r *TransferReversedRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode TransferReversed %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}
	ev, ok := decoded[0].(eventsv1.TransferReversed)
	if !ok {
		return nil
	}
	return r.pub.PublishTransferReversed(ctx, pe.EventID.String(), ev, pe.TraceID.String, pe.EventID.String())
}
