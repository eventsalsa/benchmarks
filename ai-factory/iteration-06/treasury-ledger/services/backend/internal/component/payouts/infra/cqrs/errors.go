// Package cqrs wires payouts public commands and queries onto the domain aggregate and read model.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

// ClassifyError maps payouts errors onto public sentinels and command rejections.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return public.ErrConcurrencyConflict
	}
	if mapped, ok := publicSentinel(err); ok {
		return command.Reject(mapped)
	}
	return err
}

func publicSentinel(err error) (error, bool) {
	switch {
	case errors.Is(err, domain.ErrInvalidPayoutID):
		return public.ErrInvalidPayoutID, true
	case errors.Is(err, domain.ErrInvalidExpenseID):
		return public.ErrInvalidExpenseID, true
	case errors.Is(err, domain.ErrInvalidEmployeeID):
		return public.ErrInvalidEmployeeID, true
	case errors.Is(err, domain.ErrAmountMustBePositive):
		return public.ErrAmountMustBePositive, true
	case errors.Is(err, domain.ErrUnsupportedCurrency):
		return public.ErrUnsupportedCurrency, true
	case errors.Is(err, domain.ErrPayoutNotFound):
		return public.ErrPayoutNotFound, true
	case errors.Is(err, domain.ErrGatewayRefRequired):
		return public.ErrGatewayRefRequired, true
	case errors.Is(err, domain.ErrPayoutAlreadyFailed):
		return public.ErrPayoutAlreadyFailed, true
	case errors.Is(err, domain.ErrPayoutAlreadyExecuted):
		return public.ErrPayoutAlreadyExecuted, true
	case errors.Is(err, domain.ErrFailureReasonRequired):
		return public.ErrFailureReasonRequired, true
	default:
		return nil, false
	}
}
