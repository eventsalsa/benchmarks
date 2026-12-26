package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	"github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatron), errors.Is(err, domain.ErrInvalidReason):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrDuplicateEmail), errors.Is(err, domain.ErrAlreadySuspended), errors.Is(err, domain.ErrNotSuspended), errors.Is(err, domain.ErrAlreadyErased):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrPatronErased):
		return command.Reject(public.ErrErased)
	case errors.Is(err, domain.ErrPatronNotFound):
		return command.Reject(public.ErrNotFound)
	default:
		return err
	}
}

func Register(cb *command.Bus, qb *query.Bus, repo *persistence.PatronRepository) {
	command.MustRegister(cb, command.Func[public.RegisterPatron](func(ctx context.Context, cmd public.RegisterPatron) error {
		return repo.Register(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.UpdatePatronContact](func(ctx context.Context, cmd public.UpdatePatronContact) error {
		return repo.UpdateContact(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.SuspendPatron](func(ctx context.Context, cmd public.SuspendPatron) error {
		return repo.Suspend(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.ReactivatePatron](func(ctx context.Context, cmd public.ReactivatePatron) error {
		return repo.Reactivate(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.ErasePatron](func(ctx context.Context, cmd public.ErasePatron) error {
		return repo.Erase(ctx, cmd)
	}))

	query.MustRegister(qb, query.Func[public.GetPatron, public.PatronView](func(ctx context.Context, q public.GetPatron) (public.PatronView, error) {
		v, err := repo.GetPatron(ctx, q.PatronID)
		if errors.Is(err, domain.ErrPatronNotFound) {
			return public.PatronView{}, public.ErrNotFound
		}
		return v, err
	}))
	query.MustRegister(qb, query.Func[public.ListPatrons, []public.PatronView](func(ctx context.Context, _ public.ListPatrons) ([]public.PatronView, error) {
		return repo.ListPatrons(ctx)
	}))
}
