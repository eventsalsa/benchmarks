// Package reactors holds async consumer reactors for payouts.
package reactors

import (
	"context"
	"fmt"
	"time"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/gateways"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

// Dispatcher dispatches payouts follow-up commands.
type Dispatcher interface {
	Dispatch(ctx context.Context, cmd any) error
}

// BankPayoutPolicy drives BankPayoutGateway calls for PayoutQueued events.
type BankPayoutPolicy struct {
	gateway  gateways.BankPayoutGateway
	dispatch Dispatcher
	policy   domain.BankPayoutPolicy
	clock    func() time.Time
}

// NewBankPayoutPolicy constructs the BankPayoutPolicy reactor.
func NewBankPayoutPolicy(gateway gateways.BankPayoutGateway, dispatch Dispatcher) *BankPayoutPolicy {
	return &BankPayoutPolicy{
		gateway:  gateway,
		dispatch: dispatch,
		policy:   domain.BankPayoutPolicy{},
		clock:    time.Now,
	}
}

// Name returns the policy name declared in the choreography specification.
func (*BankPayoutPolicy) Name() string {
	return public.BankPayoutPolicyName
}

// React calls BankPayoutGateway and dispatches RecordPayoutExecuted or RecordPayoutFailed.
//
//nolint:gocritic // hugeParam: matches consumer.Reactor value contract
func (r *BankPayoutPolicy) React(ctx context.Context, pe store.PersistedEvent) error {
	ev, err := persistence.FromPayoutQueued(pe)
	if err != nil {
		return failure.Permanent(err)
	}
	execCtx := cqrspostgres.ContextWithEventCausation(ctx, pe)
	payout := domain.Payout{
		ID:          ev.PayoutID,
		ExpenseID:   ev.ExpenseID,
		EmployeeID:  ev.EmployeeID,
		AmountCents: ev.AmountCents,
		Currency:    ev.Currency,
		CostCenter:  ev.CostCenter,
		Status:      domain.StatusQueued,
	}

	var outcome domain.BankPayoutOutcome
	resp, callErr := r.gateway.Execute(execCtx, gateways.Request{
		PayoutID:    ev.PayoutID,
		ExpenseID:   ev.ExpenseID,
		EmployeeID:  ev.EmployeeID,
		AmountCents: ev.AmountCents,
		Currency:    ev.Currency,
		CostCenter:  ev.CostCenter,
	})
	if callErr != nil {
		outcome.TransportError = callErr.Error()
	} else {
		outcome.StatusCode = resp.StatusCode
		outcome.Reference = resp.Reference
		outcome.DeclineReason = resp.DeclineReason
	}

	now := r.clock().UTC().Format(time.RFC3339)
	decision := r.policy.Decide(payout, outcome, now, now)
	if decision.Retryable {
		return failure.Retryable(fmt.Errorf("bank payout gateway retryable failure: %s", decision.RetryReason))
	}
	return r.dispatchDecision(execCtx, decision.Command)
}

func (r *BankPayoutPolicy) dispatchDecision(ctx context.Context, decision any) error {
	var cmd any
	switch d := decision.(type) {
	case domain.RecordPayoutExecuted:
		cmd = &commands.RecordPayoutExecuted{PayoutId: d.PayoutID, GatewayRef: d.GatewayRef}
	case domain.RecordPayoutFailed:
		cmd = &commands.RecordPayoutFailed{PayoutId: d.PayoutID, Reason: d.Reason}
	default:
		return failure.Permanent(fmt.Errorf("bank payout policy: unsupported decision %T", decision))
	}
	if err := r.dispatch.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			return failure.Permanent(err)
		}
		return err
	}
	return nil
}
