package reactors

import (
	"context"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"treasury-ledger/backend/internal/component/payouts/domain"
	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	"treasury-ledger/backend/internal/component/payouts/infra/persistence"
)

// PayoutRetryReactor dispatches RetryPayout when PayoutFailed settles.
type PayoutRetryReactor struct {
	bus    *command.Bus
	clock  func() time.Time
	policy domain.PayoutRetryPolicy
}

var _ consumer.Reactor = (*PayoutRetryReactor)(nil)

// NewPayoutRetryReactor constructs the payout retry policy reactor.
func NewPayoutRetryReactor(bus *command.Bus) *PayoutRetryReactor {
	return &PayoutRetryReactor{
		bus:   bus,
		clock: time.Now,
	}
}

// Name returns the unique consumer handler name.
func (r *PayoutRetryReactor) Name() string {
	return "payout_retry_policy"
}

// React dispatches RetryPayout with event causation restored, acknowledging business rejections.
func (r *PayoutRetryReactor) React(ctx context.Context, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[eventsv1.PayoutFailed](event)
	if err != nil {
		return failure.Permanent(err)
	}

	cmd := r.policy.OnPayoutFailed(decoded, r.clock().UTC().Format(time.RFC3339))
	dispatchCtx := cqrspostgres.ContextWithEventCausation(ctx, event)
	if err := r.bus.Dispatch(dispatchCtx, cmd); err != nil {
		if command.IsRejected(err) {
			return nil
		}
		return err
	}
	return nil
}
