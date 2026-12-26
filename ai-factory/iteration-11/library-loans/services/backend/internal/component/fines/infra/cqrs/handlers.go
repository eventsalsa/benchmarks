package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	"github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/fines/public"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidFineAmount), errors.Is(err, domain.ErrMissingWaiveReason):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrFineAlreadyAssessed), errors.Is(err, domain.ErrFineNotUnpaid):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrFineNotFound):
		return command.Reject(public.ErrNotFound)
	default:
		return err
	}
}

func Register(cb *command.Bus, qb *query.Bus, repo *persistence.FineRepository) {
	command.MustRegister(cb, command.Func[public.AssessLateFee](func(ctx context.Context, cmd public.AssessLateFee) error {
		return repo.AssessLateFee(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.PayFine](func(ctx context.Context, cmd public.PayFine) error {
		return repo.Pay(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.WaiveFine](func(ctx context.Context, cmd public.WaiveFine) error {
		return repo.Waive(ctx, cmd)
	}))

	query.MustRegister(qb, query.Func[public.ListPatronFines, []public.FineView](func(ctx context.Context, q public.ListPatronFines) ([]public.FineView, error) {
		return repo.ListPatronFines(ctx, q.PatronID, q.Status)
	}))
}
