package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	catalogpub "github.com/example/library-loans/services/backend/internal/component/catalog/public"
	catalogcmds "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqueries "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func toOASBook(v *catalogqueries.BookView) *oas.Book {
	return &oas.Book{
		BookID:        uuid.MustParse(v.GetBookId()),
		Isbn:          v.GetIsbn(),
		Title:         v.GetTitle(),
		Author:        v.GetAuthor(),
		PublishedYear: v.GetPublishedYear(),
		AddedAt:       v.GetAddedAt().AsTime().UTC(),
		UpdatedAt:     v.GetUpdatedAt().AsTime().UTC(),
	}
}

func toOASCopy(v *catalogqueries.CopyView) *oas.Copy {
	c := &oas.Copy{
		CopyID:    uuid.MustParse(v.GetCopyId()),
		BookID:    uuid.MustParse(v.GetBookId()),
		Barcode:   v.GetBarcode(),
		Status:    v.GetStatus(),
		AddedAt:   v.GetAddedAt().AsTime().UTC(),
		UpdatedAt: v.GetUpdatedAt().AsTime().UTC(),
	}
	if v.GetStatusReason() != "" {
		c.StatusReason = oas.NewOptString(v.GetStatusReason())
	}
	if v.GetActiveLoanId() != "" {
		c.ActiveLoanID = oas.NewOptString(v.GetActiveLoanId())
	}
	return c
}

func (s *Server) AddBook(ctx context.Context, req *oas.AddBookRequest) (oas.AddBookRes, error) {
	id := uuid.New()
	if req.BookID.IsSet() {
		id = req.BookID.Value
	}
	cmd := &catalogcmds.AddBook{
		BookId:        id.String(),
		Isbn:          req.Isbn,
		Title:         req.Title,
		Author:        req.Author,
		PublishedYear: req.PublishedYear,
		AddedAt:       timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrConflict):
				r := oas.AddBookConflict(errConflict())
				return &r, nil
			case errors.Is(err, catalogpub.ErrInvalidInput):
				r := oas.AddBookUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.AddBookBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*catalogqueries.BookView](ctx, s.queryBus, &catalogqueries.GetBook{BookId: id.String()})
	if err != nil {
		return nil, err
	}
	return toOASBook(view), nil
}

func (s *Server) ListBooks(ctx context.Context, params oas.ListBooksParams) (oas.ListBooksRes, error) {
	res, err := query.Execute[*catalogqueries.ListBooksResult](ctx, s.queryBus, &catalogqueries.ListBooks{
		Search: params.Search.Or(""),
		Limit:  params.Limit.Or(50),
		Offset: params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.Book, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, *toOASBook(it))
	}
	return &oas.BookListResponse{Items: items, Total: res.GetTotal()}, nil
}

func (s *Server) GetBook(ctx context.Context, params oas.GetBookParams) (oas.GetBookRes, error) {
	view, err := query.Execute[*catalogqueries.BookView](ctx, s.queryBus, &catalogqueries.GetBook{BookId: params.BookID.String()})
	if err != nil {
		if errors.Is(err, catalogpub.ErrNotFound) {
			r := oas.GetBookNotFound(errNotFound())
			return &r, nil
		}
		return nil, err
	}
	return toOASBook(view), nil
}

func (s *Server) UpdateBook(ctx context.Context, req *oas.UpdateBookRequest, params oas.UpdateBookParams) (oas.UpdateBookRes, error) {
	cmd := &catalogcmds.UpdateBook{
		BookId:        params.BookID.String(),
		Title:         req.Title,
		Author:        req.Author,
		PublishedYear: req.PublishedYear,
		UpdatedAt:     timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrNotFound):
				r := oas.UpdateBookNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, catalogpub.ErrInvalidInput):
				r := oas.UpdateBookUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.UpdateBookBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*catalogqueries.BookView](ctx, s.queryBus, &catalogqueries.GetBook{BookId: params.BookID.String()})
	if err != nil {
		return nil, err
	}
	return toOASBook(view), nil
}

func (s *Server) AddCopy(ctx context.Context, req *oas.AddCopyRequest, params oas.AddCopyParams) (oas.AddCopyRes, error) {
	id := uuid.New()
	if req.CopyID.IsSet() {
		id = req.CopyID.Value
	}
	cmd := &catalogcmds.AddCopy{
		CopyId:  id.String(),
		BookId:  params.BookID.String(),
		Barcode: req.Barcode,
		AddedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrNotFound):
				r := oas.AddCopyNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, catalogpub.ErrConflict):
				r := oas.AddCopyConflict(errConflict())
				return &r, nil
			case errors.Is(err, catalogpub.ErrInvalidInput):
				r := oas.AddCopyUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.AddCopyBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*catalogqueries.CopyView](ctx, s.queryBus, &catalogqueries.GetCopy{CopyId: id.String()})
	if err != nil {
		return nil, err
	}
	return toOASCopy(view), nil
}

func (s *Server) ListCopies(ctx context.Context, params oas.ListCopiesParams) (oas.ListCopiesRes, error) {
	bookID := ""
	if params.BookID.IsSet() {
		bookID = params.BookID.Value.String()
	}
	res, err := query.Execute[*catalogqueries.ListCopiesResult](ctx, s.queryBus, &catalogqueries.ListCopies{
		BookId: bookID,
		Status: params.Status.Or(""),
		Limit:  params.Limit.Or(50),
		Offset: params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.Copy, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, *toOASCopy(it))
	}
	return &oas.CopyListResponse{Items: items, Total: res.GetTotal()}, nil
}

func (s *Server) GetCopy(ctx context.Context, params oas.GetCopyParams) (oas.GetCopyRes, error) {
	view, err := query.Execute[*catalogqueries.CopyView](ctx, s.queryBus, &catalogqueries.GetCopy{CopyId: params.CopyID.String()})
	if err != nil {
		if errors.Is(err, catalogpub.ErrNotFound) {
			r := oas.GetCopyNotFound(errNotFound())
			return &r, nil
		}
		return nil, err
	}
	return toOASCopy(view), nil
}

func (s *Server) ReleaseQuarantine(ctx context.Context, params oas.ReleaseQuarantineParams) (oas.ReleaseQuarantineRes, error) {
	cmd := &catalogcmds.ReleaseQuarantine{
		CopyId:     params.CopyID.String(),
		ReleasedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrNotFound):
				r := oas.ReleaseQuarantineNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, catalogpub.ErrConflict):
				r := oas.ReleaseQuarantineConflict(errConflict())
				return &r, nil
			}
			r := oas.ReleaseQuarantineBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*catalogqueries.CopyView](ctx, s.queryBus, &catalogqueries.GetCopy{CopyId: params.CopyID.String()})
	if err != nil {
		return nil, err
	}
	return toOASCopy(view), nil
}

func (s *Server) RetireCopy(ctx context.Context, req *oas.ReasonRequest, params oas.RetireCopyParams) (oas.RetireCopyRes, error) {
	cmd := &catalogcmds.RetireCopy{
		CopyId:    params.CopyID.String(),
		Reason:    req.Reason,
		RetiredAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, catalogpub.ErrNotFound):
				r := oas.RetireCopyNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, catalogpub.ErrConflict):
				r := oas.RetireCopyConflict(errConflict())
				return &r, nil
			case errors.Is(err, catalogpub.ErrInvalidInput):
				r := oas.RetireCopyUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.RetireCopyBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*catalogqueries.CopyView](ctx, s.queryBus, &catalogqueries.GetCopy{CopyId: params.CopyID.String()})
	if err != nil {
		return nil, err
	}
	return toOASCopy(view), nil
}
