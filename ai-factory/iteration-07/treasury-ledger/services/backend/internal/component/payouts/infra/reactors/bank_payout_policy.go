package reactors

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/gateways"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/infra/persistence"
)

// BankPayoutPolicy dispatches outbound bank transfers for queued and retried payouts.
type BankPayoutPolicy struct {
	bus     *command.Bus
	gateway *gateways.BankPayoutGateway
	loader  *persistence.StateLoader
}

var _ consumer.Reactor = (*BankPayoutPolicy)(nil)

// NewBankPayoutPolicy constructs the BankPayoutPolicy reactor.
func NewBankPayoutPolicy(
	bus *command.Bus,
	gateway *gateways.BankPayoutGateway,
	loader *persistence.StateLoader,
) *BankPayoutPolicy {
	return &BankPayoutPolicy{
		bus:     bus,
		gateway: gateway,
		loader:  loader,
	}
}

// Name returns the reactor checkpoint name.
func (p *BankPayoutPolicy) Name() string {
	return "bank_payout_policy"
}

// React calls BankPayoutGateway and dispatches FailPayout on permanent refusal.
func (p *BankPayoutPolicy) React(ctx context.Context, pe store.PersistedEvent) error {
	state, err := p.loader.Load(ctx, pe.StreamID)
	if err != nil {
		return fmt.Errorf("load payout %s: %w", pe.StreamID, err)
	}

	callCtx := cqrspostgres.ContextWithEventCausation(ctx, pe)
	transferErr := p.gateway.RequestTransfer(callCtx, gateways.TransferRequest{
		PayoutID:    state.PayoutID,
		ExpenseID:   state.ExpenseID,
		SubmitterID: state.SubmitterID,
		AmountCents: state.AmountCents,
		Currency:    state.Currency,
	})
	if transferErr == nil {
		return nil
	}

	var refusal *gateways.PermanentRefusalError
	if !errors.As(transferErr, &refusal) {
		return transferErr
	}

	reason := strings.TrimSpace(refusal.Reason)
	if reason == "" {
		reason = transferErr.Error()
	}
	failErr := p.bus.Dispatch(callCtx, domain.FailPayout{
		PayoutID: pe.StreamID,
		Reason:   reason,
	})
	if failErr == nil || command.IsRejected(failErr) {
		return nil
	}
	return failErr
}
