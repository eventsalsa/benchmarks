package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	catpersist "github.com/example/library-loans/services/backend/internal/component/catalog/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogcommandsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqueriesv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
)

func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidBookMetadata):
		return errors.Join(public.ErrInvalidInput, err)
	case errors.Is(err, domain.ErrBookNotFound), errors.Is(err, domain.ErrCopyNotFound):
		return errors.Join(public.ErrNotFound, err)
	case errors.Is(err, domain.ErrISBNAlreadyExists),
		errors.Is(err, domain.ErrBarcodeAlreadyExist),
		errors.Is(err, domain.ErrCopyUnavailable),
		errors.Is(err, domain.ErrCopyNotQuarantined),
		errors.Is(err, domain.ErrCopyCheckedOut):
		return errors.Join(public.ErrConflict, err)
	default:
		return nil
	}
}

func Register(
	cmdBus *command.Bus,
	qryBus *query.Bus,
	repo *catpersist.Repo,
	bookAdapter persistence.Adapter[domain.Book, any],
	copyAdapter persistence.Adapter[domain.Copy, any],
) error {
	addBook, err := persistence.NewCommandHandler(bookAdapter,
		func(cmd *catalogcommandsv1.AddBook) string { return cmd.GetBookId() },
		func(state domain.Book, cmd *catalogcommandsv1.AddBook) ([]any, error) {
			return domain.DecideAddBook(state, domain.AddBook{
				BookID: cmd.GetBookId(),
				ISBN:   cmd.GetIsbn(),
				Title:  cmd.GetTitle(),
				Author: cmd.GetAuthor(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, addBook); err != nil {
		return err
	}

	addCopy, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd *catalogcommandsv1.AddCopy) string { return cmd.GetCopyId() },
		func(state domain.Copy, cmd *catalogcommandsv1.AddCopy) ([]any, error) {
			return domain.DecideAddCopy(state, domain.AddCopy{
				CopyID:  cmd.GetCopyId(),
				BookID:  cmd.GetBookId(),
				Barcode: cmd.GetBarcode(),
			})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, addCopy); err != nil {
		return err
	}

	releaseCopy, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd *catalogcommandsv1.ReleaseCopyFromQuarantine) string { return cmd.GetCopyId() },
		func(state domain.Copy, cmd *catalogcommandsv1.ReleaseCopyFromQuarantine) ([]any, error) {
			return domain.DecideReleaseCopyFromQuarantine(state, domain.ReleaseCopyFromQuarantine{CopyID: cmd.GetCopyId()})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, releaseCopy); err != nil {
		return err
	}

	retireCopy, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd *catalogcommandsv1.RetireCopy) string { return cmd.GetCopyId() },
		func(state domain.Copy, cmd *catalogcommandsv1.RetireCopy) ([]any, error) {
			return domain.DecideRetireCopy(state, domain.RetireCopy{CopyID: cmd.GetCopyId()})
		},
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, retireCopy); err != nil {
		return err
	}

	// Internal policy-only commands registered directly as domain types.
	markCheckedOut, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd domain.MarkCopyCheckedOut) string { return cmd.CopyID },
		domain.DecideMarkCopyCheckedOut,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, markCheckedOut); err != nil {
		return err
	}

	restock, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd domain.RestockCopy) string { return cmd.CopyID },
		domain.DecideRestockCopy,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, restock); err != nil {
		return err
	}

	quarantine, err := persistence.NewCommandHandler(copyAdapter,
		func(cmd domain.QuarantineCopy) string { return cmd.CopyID },
		domain.DecideQuarantineCopy,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, quarantine); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*catalogqueriesv1.GetBook, *catalogqueriesv1.BookView](
		func(ctx context.Context, q *catalogqueriesv1.GetBook) (*catalogqueriesv1.BookView, error) {
			v, err := repo.GetBook(ctx, q.GetBookId())
			if errors.Is(err, domain.ErrBookNotFound) {
				return nil, public.ErrNotFound
			}
			return v, err
		},
	)); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*catalogqueriesv1.ListBooks, *catalogqueriesv1.BookList](
		func(ctx context.Context, _ *catalogqueriesv1.ListBooks) (*catalogqueriesv1.BookList, error) {
			return repo.ListBooks(ctx)
		},
	)); err != nil {
		return err
	}

	if err := query.Register(qryBus, query.Func[*catalogqueriesv1.GetCopy, *catalogqueriesv1.CopyView](
		func(ctx context.Context, q *catalogqueriesv1.GetCopy) (*catalogqueriesv1.CopyView, error) {
			v, err := repo.GetCopy(ctx, q.GetCopyId())
			if errors.Is(err, domain.ErrCopyNotFound) {
				return nil, public.ErrNotFound
			}
			return v, err
		},
	)); err != nil {
		return err
	}

	return query.Register(qryBus, query.Func[*catalogqueriesv1.ListCopies, *catalogqueriesv1.CopyList](
		func(ctx context.Context, q *catalogqueriesv1.ListCopies) (*catalogqueriesv1.CopyList, error) {
			return repo.ListCopies(ctx, q.GetBookId())
		},
	))
}
