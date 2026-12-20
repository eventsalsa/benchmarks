package reactors

import (
	"context"
	"encoding/json"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
	reimbursementv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
)

type BankTransferFunc func(ctx context.Context, req domain.BankPayoutRequest) (domain.BankPayoutResult, error)

type BankPayoutReactor struct {
	transfer BankTransferFunc
	bus      *command.Bus
	clock    func() time.Time
}

func NewBankPayoutReactor(
	transfer BankTransferFunc,
	bus *command.Bus,
	clock func() time.Time,
) *BankPayoutReactor {
	return &BankPayoutReactor{
		transfer: transfer,
		bus:      bus,
		clock:    clock,
	}
}

func (r *BankPayoutReactor) Name() string {
	return "BankPayoutReactor"
}

func (r *BankPayoutReactor) React(ctx context.Context, event store.PersistedEvent) error {
	var requested reimbursementv1.PayoutRequested
	if err := json.Unmarshal(event.Payload, &requested); err != nil {
		return failure.Permanent(err)
	}
	result, err := r.transfer(ctx, domain.BankPayoutRequest{
		ReimbursementID: requested.ReimbursementID,
		ExpenseID:       requested.ExpenseID,
		EmployeeID:      requested.EmployeeID,
		Currency:        requested.Currency,
		AmountCents:     requested.AmountCents,
	})
	if err != nil {
		return err
	}
	execCtx := cqrspostgres.ContextWithEventCausation(ctx, event)
	outcome := domain.PayoutOutcome{
		ReimbursementID: requested.ReimbursementID,
		OccurredAt:      r.clock().UTC(),
	}
	if result.Declined {
		outcome.FailureReason = result.FailureReason
		return r.bus.Dispatch(execCtx, domain.PayoutFailedFromOutcome(outcome))
	}
	outcome.BankReference = result.BankReference
	return r.bus.Dispatch(execCtx, domain.PayoutSucceededFromOutcome(outcome))
}

var _ consumer.Reactor = (*BankPayoutReactor)(nil)
