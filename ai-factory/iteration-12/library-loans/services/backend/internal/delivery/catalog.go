package delivery

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	catalogcommandsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/commands/v1"
	catalogqueriesv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func toBookResponse(v *catalogqueriesv1.BookView) oas.BookResponse {
	return oas.BookResponse{
		BookID: v.GetBookId(),
		Isbn:   v.GetIsbn(),
		Title:  v.GetTitle(),
		Author: v.GetAuthor(),
	}
}

func toCopyResponse(v *catalogqueriesv1.CopyView) oas.CopyResponse {
	return oas.CopyResponse{
		CopyID:           v.GetCopyId(),
		BookID:           v.GetBookId(),
		Barcode:          v.GetBarcode(),
		Status:           v.GetStatus(),
		QuarantineReason: v.GetQuarantineReason(),
	}
}

func (h *Handler) AddBook(ctx context.Context, req *oas.AddBookRequest) (oas.AddBookRes, error) {
	id := uuid.NewString()
	if err := h.cmdBus.Dispatch(ctx, &catalogcommandsv1.AddBook{
		BookId: id,
		Isbn:   req.Isbn,
		Title:  req.Title,
		Author: req.Author,
	}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*catalogqueriesv1.BookView](ctx, h.qryBus, &catalogqueriesv1.GetBook{BookId: id})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toBookResponse(view)
	return &r, nil
}

func (h *Handler) GetBook(ctx context.Context, params oas.GetBookParams) (oas.GetBookRes, error) {
	view, err := query.Execute[*catalogqueriesv1.BookView](ctx, h.qryBus, &catalogqueriesv1.GetBook{BookId: params.BookId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toBookResponse(view)
	return &r, nil
}

func (h *Handler) ListBooks(ctx context.Context) (oas.ListBooksRes, error) {
	list, err := query.Execute[*catalogqueriesv1.BookList](ctx, h.qryBus, &catalogqueriesv1.ListBooks{})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(oas.ListBooksOKApplicationJSON, 0, len(list.GetBooks()))
	for _, b := range list.GetBooks() {
		out = append(out, toBookResponse(b))
	}
	return &out, nil
}

func (h *Handler) AddCopy(ctx context.Context, req *oas.AddCopyRequest, params oas.AddCopyParams) (oas.AddCopyRes, error) {
	id := uuid.NewString()
	if err := h.cmdBus.Dispatch(ctx, &catalogcommandsv1.AddCopy{
		CopyId:  id,
		BookId:  params.BookId,
		Barcode: req.Barcode,
	}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*catalogqueriesv1.CopyView](ctx, h.qryBus, &catalogqueriesv1.GetCopy{CopyId: id})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toCopyResponse(view)
	return &r, nil
}

func (h *Handler) GetCopy(ctx context.Context, params oas.GetCopyParams) (oas.GetCopyRes, error) {
	view, err := query.Execute[*catalogqueriesv1.CopyView](ctx, h.qryBus, &catalogqueriesv1.GetCopy{CopyId: params.CopyId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toCopyResponse(view)
	return &r, nil
}

func (h *Handler) ListCopies(ctx context.Context, params oas.ListCopiesParams) (oas.ListCopiesRes, error) {
	list, err := query.Execute[*catalogqueriesv1.CopyList](ctx, h.qryBus, &catalogqueriesv1.ListCopies{BookId: params.BookId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(oas.ListCopiesOKApplicationJSON, 0, len(list.GetCopies()))
	for _, c := range list.GetCopies() {
		out = append(out, toCopyResponse(c))
	}
	return &out, nil
}

func (h *Handler) ReleaseCopyFromQuarantine(ctx context.Context, params oas.ReleaseCopyFromQuarantineParams) (oas.ReleaseCopyFromQuarantineRes, error) {
	if err := h.cmdBus.Dispatch(ctx, &catalogcommandsv1.ReleaseCopyFromQuarantine{CopyId: params.CopyId}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*catalogqueriesv1.CopyView](ctx, h.qryBus, &catalogqueriesv1.GetCopy{CopyId: params.CopyId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toCopyResponse(view)
	return &r, nil
}

func (h *Handler) RetireCopy(ctx context.Context, params oas.RetireCopyParams) (oas.RetireCopyRes, error) {
	if err := h.cmdBus.Dispatch(ctx, &catalogcommandsv1.RetireCopy{CopyId: params.CopyId}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*catalogqueriesv1.CopyView](ctx, h.qryBus, &catalogqueriesv1.GetCopy{CopyId: params.CopyId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toCopyResponse(view)
	return &r, nil
}
