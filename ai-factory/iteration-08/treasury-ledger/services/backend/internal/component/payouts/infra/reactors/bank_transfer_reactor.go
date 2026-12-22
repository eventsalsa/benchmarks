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
	"treasury-ledger/backend/internal/component/payouts/infra/gateways"
	"treasury-ledger/backend/internal/component/payouts/infra/persistence"
)

// BankTransferReactor dispatches RecordBankSubmissionOutcome after calling the bank gateway.
type BankTransferReactor struct {
	bus     *command.Bus
	gateway *gateways.BankPayoutGateway
	clock   func() time.Time
	policy  domain.BankTransferPolicy
}

var _ consumer.Reactor = (*BankTransferReactor)(nil)

// NewBankTransferReactor constructs the bank transfer policy reactor.
func NewBankTransferReactor(bus *command.Bus, gateway *gateways.BankPayoutGateway) *BankTransferReactor {
	return &BankTransferReactor{
		bus:     bus,
		gateway: gateway,
		clock:   time.Now,
	}
}

// Name returns the unique consumer handler name.
func (r *BankTransferReactor) Name() string {
	return "bank_transfer_policy"
}

// React calls the bank gateway and dispatches the resulting outcome command.
func (r *BankTransferReactor) React(ctx context.Context, event store.PersistedEvent) error {
	decoded, err := persistence.FromESEventAs[eventsv1.PayoutSubmissionPrepared](event)
	if err != nil {
		return failure.Permanent(err)
	}

	outcome, err := r.gateway.SubmitTransfer(ctx, decoded.PayoutID, decoded.AmountCents)
	if err != nil {
		return failure.Retryable(err)
	}

	cmd := r.policy.OnBankTransferResult(decoded, outcome, r.clock().UTC().Format(time.RFC3339))
	dispatchCtx := cqrspostgres.ContextWithEventCausation(ctx, event)
	if err := r.bus.Dispatch(dispatchCtx, cmd); err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
	return nil
}
