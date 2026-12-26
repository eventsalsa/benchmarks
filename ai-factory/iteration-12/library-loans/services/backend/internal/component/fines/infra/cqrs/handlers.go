package cqrs

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	finespersist "github.com/example/library-loans/services/backend/internal/component/fines/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/fines/public"
	finescommandsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	finesqueriesv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidOverdueDays):
		return errors.Join(public.ErrInvalidInput, err)
	case errors.Is(err, domain.ErrFineNotFound):
		return errors.Join(public.ErrNotFound, err)
	case errors.Is(err, domain.ErrFineAlreadyPaid):
		return errors.Join(public.ErrConflict, err)
	default:
		return nil
	}
}

func Register(cmdBus *command.Bus, qryBus *query.Bus, repo *finespersist.Repo, adapter persistence.Adapter[domain.Fine, any]) error {
	assess, err := persistence.NewCommandHandler(adapter,
		func(cmd domain.AssessLateFee) string { return cmd.FineID },
		domain.DecideAssessLateFee,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, assess); err != nil {
		return err
	}

	pay, err := persistence.NewCommandHandler(adapter,
		func(cmd *finescommandsv1.PayFine) string { return cmd.GetFineId() },
		func(state domain.Fine, cmd *finescommandsv1.PayFine) ([]any, error) {
			return domain.DecidePayFine(state, domain.PayFine{
				FineID: cmd.GetFineId(),
				PaidAt: time.Now().UTC(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, pay); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*finesqueriesv1.GetFine, *finesqueriesv1.FineView](
		func(ctx context.Context, q *finesqueriesv1.GetFine) (*finesqueriesv1.FineView, error) {
			v, err := repo.GetFine(ctx, q.GetFineId())
			if errors.Is(err, domain.ErrFineNotFound) {
				return nil, public.ErrNotFound
			}
			return v, err
		},
	)); err != nil {
		return err
	}

	return query.Register(qryBus, query.Func[*finesqueriesv1.ListPatronFines, *finesqueriesv1.FineList](
		func(ctx context.Context, q *finesqueriesv1.ListPatronFines) (*finesqueriesv1.FineList, error) {
			return repo.ListPatronFines(ctx, q.GetPatronId())
		},
	))
}
