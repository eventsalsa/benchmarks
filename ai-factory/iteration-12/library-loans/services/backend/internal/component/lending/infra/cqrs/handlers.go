package cqrs

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	lendpersist "github.com/example/library-loans/services/backend/internal/component/lending/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingcommandsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	lendingqueriesv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidLoanPeriod):
		return errors.Join(public.ErrInvalidInput, err)
	case errors.Is(err, domain.ErrLoanNotFound):
		return errors.Join(public.ErrNotFound, err)
	case errors.Is(err, domain.ErrCopyAlreadyChecked), errors.Is(err, domain.ErrLoanAlreadyReturned):
		return errors.Join(public.ErrConflict, err)
	default:
		return nil
	}
}

func Register(cmdBus *command.Bus, qryBus *query.Bus, repo *lendpersist.Repo, adapter persistence.Adapter[domain.Loan, any]) error {
	checkout, err := persistence.NewCommandHandler(adapter,
		func(cmd *lendingcommandsv1.CheckoutCopy) string { return cmd.GetLoanId() },
		func(state domain.Loan, cmd *lendingcommandsv1.CheckoutCopy) ([]any, error) {
			checkedOutAt := time.Now().UTC()
			if ts := cmd.GetCheckedOutAt(); ts != nil && ts.IsValid() {
				checkedOutAt = ts.AsTime().UTC()
			}
			dueAt := checkedOutAt.Add(domain.DefaultLoanDuration)
			if ts := cmd.GetDueAt(); ts != nil && ts.IsValid() {
				dueAt = ts.AsTime().UTC()
			}
			return domain.DecideCheckoutCopy(state, domain.CheckoutCopy{
				LoanID:       cmd.GetLoanId(),
				PatronID:     cmd.GetPatronId(),
				CopyID:       cmd.GetCopyId(),
				CheckedOutAt: checkedOutAt,
				DueAt:        dueAt,
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, checkout); err != nil {
		return err
	}

	ret, err := persistence.NewCommandHandler(adapter,
		func(cmd *lendingcommandsv1.ReturnCopy) string { return cmd.GetLoanId() },
		func(state domain.Loan, cmd *lendingcommandsv1.ReturnCopy) ([]any, error) {
			returnedAt := time.Now().UTC()
			if ts := cmd.GetReturnedAt(); ts != nil && ts.IsValid() {
				returnedAt = ts.AsTime().UTC()
			}
			return domain.DecideReturnCopy(state, domain.ReturnCopy{
				LoanID:     cmd.GetLoanId(),
				ReturnedAt: returnedAt,
				Damaged:    cmd.GetDamaged(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, ret); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*lendingqueriesv1.GetLoan, *lendingqueriesv1.LoanView](
		func(ctx context.Context, q *lendingqueriesv1.GetLoan) (*lendingqueriesv1.LoanView, error) {
			v, err := repo.GetLoan(ctx, q.GetLoanId())
			if errors.Is(err, domain.ErrLoanNotFound) {
				return nil, public.ErrNotFound
			}
			return v, err
		},
	)); err != nil {
		return err
	}

	return query.Register(qryBus, query.Func[*lendingqueriesv1.ListPatronLoans, *lendingqueriesv1.LoanList](
		func(ctx context.Context, q *lendingqueriesv1.ListPatronLoans) (*lendingqueriesv1.LoanList, error) {
			return repo.ListPatronLoans(ctx, q.GetPatronId())
		},
	))
}
