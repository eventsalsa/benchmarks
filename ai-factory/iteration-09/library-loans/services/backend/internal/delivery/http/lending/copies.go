package lendinghttp

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
)

func (h *Handler) AddCopy(ctx context.Context, req *ogen.CopyCreateRequest) (*ogen.Copy, error) {
	copyID, err := optionalUUID(req.CopyID)
	if err != nil {
		return nil, err
	}
	var isbn *string
	if value, ok := req.Isbn.Get(); ok {
		isbn = &value
	}
	cmd := publiccommands.AddCopy{
		CopyID:  copyID,
		Title:   req.Title,
		ISBN:    isbn,
		AddedAt: timestampOrNow(req.AddedAt),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	view, err := query.Execute[publicqueries.CopyView](ctx, h.queries, publicqueries.GetCopy{CopyID: copyID})
	if err != nil {
		return nil, err
	}
	response := copyResponse(view)
	return &response, nil
}

func (h *Handler) GetCopy(ctx context.Context, params ogen.GetCopyParams) (*ogen.Copy, error) {
	copyID, err := canonicalUUID(params.CopyId)
	if err != nil {
		return nil, err
	}
	view, err := query.Execute[publicqueries.CopyView](ctx, h.queries, publicqueries.GetCopy{CopyID: copyID})
	if err != nil {
		return nil, err
	}
	response := copyResponse(view)
	return &response, nil
}

func copyResponse(view publicqueries.CopyView) ogen.Copy {
	isbn := ogen.NilString{Null: true}
	if view.ISBN != nil {
		isbn = ogen.NewNilString(*view.ISBN)
	}
	return ogen.Copy{
		CopyID:  view.CopyID,
		Title:   view.Title,
		Isbn:    isbn,
		Status:  ogen.CopyStatus(view.Status),
		AddedAt: view.AddedAt,
	}
}
