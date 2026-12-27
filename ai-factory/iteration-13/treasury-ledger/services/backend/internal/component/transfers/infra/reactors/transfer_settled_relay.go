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

// TransferSettledRelay relays committed TransferSettled domain events directly
// from the transfers event store onto NATS JetStream as
// transfers.integration.transfer_settled.v1.
type TransferSettledRelay struct {
	pool  *pgxpool.Pool
	codec *persistence.EventCodec
	pub   messaging.TransferSettledPublisher
}

var _ consumer.Reactor = (*TransferSettledRelay)(nil)

// NewTransferSettledRelay constructs a TransferSettledRelay.
func NewTransferSettledRelay(
	pool *pgxpool.Pool,
	codec *persistence.EventCodec,
	pub messaging.TransferSettledPublisher,
) (*TransferSettledRelay, error) {
	if pool == nil || codec == nil || pub == nil {
		return nil, fmt.Errorf("TransferSettledRelay: all dependencies must be non-nil")
	}
	return &TransferSettledRelay{
		pool:  pool,
		codec: codec,
		pub:   pub,
	}, nil
}

// Name returns the consumer handler name.
func (*TransferSettledRelay) Name() string { return "TransferSettledRelay" }

// React decodes TransferSettled and publishes the cross-context integration contract.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor signature
func (r *TransferSettledRelay) React(ctx context.Context, pe store.PersistedEvent) error {
	decoded, err := r.codec.Decode(ctx, r.pool, []store.PersistedEvent{pe})
	if err != nil {
		return fmt.Errorf("decode TransferSettled %s: %w", pe.EventID, err)
	}
	if len(decoded) != 1 {
		return fmt.Errorf("expected 1 decoded event for %s, got %d", pe.EventID, len(decoded))
	}
	ev, ok := decoded[0].(eventsv1.TransferSettled)
	if !ok {
		return nil
	}
	return r.pub.PublishTransferSettled(ctx, pe.EventID.String(), ev, pe.TraceID.String, pe.EventID.String())
}
