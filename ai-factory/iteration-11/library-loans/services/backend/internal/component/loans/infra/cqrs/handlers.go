package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/loans/domain"
	"github.com/example/library-loans/services/backend/internal/component/loans/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/loans/public"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidReturnCondition):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrPatronNotEligible), errors.Is(err, domain.ErrCopyNotAvailable),
		errors.Is(err, domain.ErrMaxActiveLoansReached), errors.Is(err, domain.ErrCopyAlreadyCheckedOut),
		errors.Is(err, domain.ErrLoanAlreadyReturned):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrLoanNotFound):
		return command.Reject(public.ErrNotFound)
	default:
		return err
	}
}

func Register(cb *command.Bus, qb *query.Bus, repo *persistence.LoanRepository) {
	command.MustRegister(cb, command.Func[public.CheckoutCopy](func(ctx context.Context, cmd public.CheckoutCopy) error {
		return repo.Checkout(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.ReturnCopy](func(ctx context.Context, cmd public.ReturnCopy) error {
		return repo.Return(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.SyncPatronStatus](func(ctx context.Context, cmd public.SyncPatronStatus) error {
		return repo.SyncPatronStatus(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.SyncCopyStatus](func(ctx context.Context, cmd public.SyncCopyStatus) error {
		return repo.SyncCopyStatus(ctx, cmd)
	}))

	query.MustRegister(qb, query.Func[public.GetLoan, public.LoanView](func(ctx context.Context, q public.GetLoan) (public.LoanView, error) {
		v, err := repo.GetLoan(ctx, q.LoanID)
		if errors.Is(err, domain.ErrLoanNotFound) {
			return public.LoanView{}, public.ErrNotFound
		}
		return v, err
	}))
	query.MustRegister(qb, query.Func[public.ListPatronLoans, []public.LoanView](func(ctx context.Context, q public.ListPatronLoans) ([]public.LoanView, error) {
		return repo.ListPatronLoans(ctx, q.PatronID)
	}))
}
