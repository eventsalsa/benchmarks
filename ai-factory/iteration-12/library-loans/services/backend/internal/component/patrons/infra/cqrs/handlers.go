package cqrs

import (
	"context"
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	patpersist "github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
	patronscommandsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqueriesv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidContactDetails):
		return errors.Join(public.ErrInvalidInput, err)
	case errors.Is(err, domain.ErrPatronNotFound):
		return errors.Join(public.ErrNotFound, err)
	case errors.Is(err, domain.ErrEmailAlreadyExists), errors.Is(err, domain.ErrPatronNotSuspended):
		return errors.Join(public.ErrConflict, err)
	case errors.Is(err, domain.ErrPatronErased):
		return errors.Join(public.ErrErased, err)
	default:
		return nil
	}
}

func Register(cmdBus *command.Bus, qryBus *query.Bus, repo *patpersist.Repo, adapter persistence.Adapter[domain.Patron, any]) error {
	regHandler, err := persistence.NewCommandHandler(adapter,
		func(cmd *patronscommandsv1.RegisterPatron) string { return cmd.GetPatronId() },
		func(state domain.Patron, cmd *patronscommandsv1.RegisterPatron) ([]any, error) {
			return domain.DecideRegisterPatron(state, domain.RegisterPatron{
				PatronID:     cmd.GetPatronId(),
				FullName:     cmd.GetFullName(),
				Email:        cmd.GetEmail(),
				Phone:        cmd.GetPhone(),
				Address:      cmd.GetAddress(),
				RegisteredAt: time.Now().UTC(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, regHandler); err != nil {
		return err
	}

	updHandler, err := persistence.NewCommandHandler(adapter,
		func(cmd *patronscommandsv1.UpdatePatronContact) string { return cmd.GetPatronId() },
		func(state domain.Patron, cmd *patronscommandsv1.UpdatePatronContact) ([]any, error) {
			return domain.DecideUpdatePatronContact(state, domain.UpdatePatronContact{
				PatronID: cmd.GetPatronId(),
				Email:    cmd.GetEmail(),
				Phone:    cmd.GetPhone(),
				Address:  cmd.GetAddress(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, updHandler); err != nil {
		return err
	}

	eraseHandler, err := persistence.NewCommandHandler(adapter,
		func(cmd *patronscommandsv1.ErasePatron) string { return cmd.GetPatronId() },
		func(state domain.Patron, cmd *patronscommandsv1.ErasePatron) ([]any, error) {
			return domain.DecideErasePatron(state, domain.ErasePatron{
				PatronID: cmd.GetPatronId(),
				ErasedAt: time.Now().UTC(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, eraseHandler); err != nil {
		return err
	}

	// Internal policy-only command registered directly as domain type.
	suspendHandler, err := persistence.NewCommandHandler(adapter,
		func(cmd domain.SuspendPatron) string { return cmd.PatronID },
		domain.DecideSuspendPatron,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, suspendHandler); err != nil {
		return err
	}

	liftHandler, err := persistence.NewCommandHandler(adapter,
		func(cmd *patronscommandsv1.LiftPatronSuspension) string { return cmd.GetPatronId() },
		func(state domain.Patron, cmd *patronscommandsv1.LiftPatronSuspension) ([]any, error) {
			return domain.DecideLiftPatronSuspension(state, domain.LiftPatronSuspension{
				PatronID: cmd.GetPatronId(),
				LiftedBy: cmd.GetLiftedBy(),
				Reason:   cmd.GetReason(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, liftHandler); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*patronsqueriesv1.GetPatron, *patronsqueriesv1.PatronView](
		func(ctx context.Context, q *patronsqueriesv1.GetPatron) (*patronsqueriesv1.PatronView, error) {
			view, err := repo.GetPatron(ctx, q.GetPatronId())
			if errors.Is(err, domain.ErrPatronNotFound) {
				return nil, public.ErrNotFound
			}
			return view, err
		},
	)); err != nil {
		return err
	}

	return query.Register(qryBus, query.Func[*patronsqueriesv1.GetPatronByEmail, *patronsqueriesv1.PatronView](
		func(ctx context.Context, q *patronsqueriesv1.GetPatronByEmail) (*patronsqueriesv1.PatronView, error) {
			view, err := repo.GetPatronByEmail(ctx, q.GetEmail())
			if errors.Is(err, domain.ErrPatronNotFound) {
				return nil, public.ErrNotFound
			}
			return view, err
		},
	))
}
