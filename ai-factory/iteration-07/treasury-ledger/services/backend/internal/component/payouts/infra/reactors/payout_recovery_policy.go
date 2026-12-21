package reactors

import (
	"context"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
)

// PayoutRecoveryPolicy reacts to deferred payouts by dispatching RetryPayout automatically.
type PayoutRecoveryPolicy struct {
	bus *command.Bus
}

var _ consumer.Reactor = (*PayoutRecoveryPolicy)(nil)

// NewPayoutRecoveryPolicy constructs the PayoutRecoveryPolicy reactor.
func NewPayoutRecoveryPolicy(bus *command.Bus) *PayoutRecoveryPolicy {
	return &PayoutRecoveryPolicy{bus: bus}
}

// Name returns the reactor checkpoint name.
func (p *PayoutRecoveryPolicy) Name() string {
	return "payout_recovery_policy"
}

// React restores event causation and dispatches the policy-generated RetryPayout command.
func (p *PayoutRecoveryPolicy) React(ctx context.Context, pe store.PersistedEvent) error {
	cmd := domain.PayoutRecoveryPolicy(pe.StreamID)
	dispatchCtx := cqrspostgres.ContextWithEventCausation(ctx, pe)
	err := p.bus.Dispatch(dispatchCtx, cmd)
	if err == nil || command.IsRejected(err) {
		return nil
	}
	return err
}
