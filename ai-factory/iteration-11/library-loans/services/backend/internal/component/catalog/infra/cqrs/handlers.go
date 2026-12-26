package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	"github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidBook), errors.Is(err, domain.ErrInvalidBarcode):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrDuplicateISBN), errors.Is(err, domain.ErrDuplicateBarcode),
		errors.Is(err, domain.ErrCopyNotAvailable), errors.Is(err, domain.ErrCopyNotQuarantined),
		errors.Is(err, domain.ErrCopyCheckedOut), errors.Is(err, domain.ErrCopyRetired):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrBookNotFound), errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(public.ErrNotFound)
	default:
		return err
	}
}

func Register(cb *command.Bus, qb *query.Bus, repo *persistence.CatalogRepository) {
	command.MustRegister(cb, command.Func[public.RegisterBook](func(ctx context.Context, cmd public.RegisterBook) error {
		return repo.RegisterBook(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.AddCopy](func(ctx context.Context, cmd public.AddCopy) error {
		return repo.AddCopy(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.MarkCopyCheckedOut](func(ctx context.Context, cmd public.MarkCopyCheckedOut) error {
		return repo.MarkCheckedOut(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.RestockCopy](func(ctx context.Context, cmd public.RestockCopy) error {
		return repo.Restock(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.QuarantineCopy](func(ctx context.Context, cmd public.QuarantineCopy) error {
		return repo.Quarantine(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.ReleaseCopyFromQuarantine](func(ctx context.Context, cmd public.ReleaseCopyFromQuarantine) error {
		return repo.ReleaseFromQuarantine(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.RetireCopy](func(ctx context.Context, cmd public.RetireCopy) error {
		return repo.Retire(ctx, cmd)
	}))

	query.MustRegister(qb, query.Func[public.GetCopy, public.CopyView](func(ctx context.Context, q public.GetCopy) (public.CopyView, error) {
		v, err := repo.GetCopy(ctx, q.CopyID)
		if errors.Is(err, domain.ErrCopyNotFound) {
			return public.CopyView{}, public.ErrNotFound
		}
		return v, err
	}))
	query.MustRegister(qb, query.Func[public.ListCatalog, []public.CopyView](func(ctx context.Context, _ public.ListCatalog) ([]public.CopyView, error) {
		return repo.ListCatalog(ctx)
	}))
}
