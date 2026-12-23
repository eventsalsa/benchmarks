package lendinghttp

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
)

func (h *Handler) RegisterPatron(ctx context.Context, req *ogen.PatronCreateRequest) (*ogen.Patron, error) {
	patronID, err := optionalUUID(req.PatronID)
	if err != nil {
		return nil, err
	}
	cmd := publiccommands.RegisterPatron{
		PatronID:     patronID,
		FullName:     req.FullName,
		Email:        req.Email,
		Phone:        req.Phone,
		RegisteredAt: timestampOrNow(req.RegisteredAt),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.loadPatron(ctx, patronID)
}

func (h *Handler) UpdatePatronContact(ctx context.Context, req *ogen.PatronContactUpdateRequest, params ogen.UpdatePatronContactParams) (*ogen.Patron, error) {
	patronID, err := canonicalUUID(params.PatronId)
	if err != nil {
		return nil, err
	}
	cmd := publiccommands.UpdatePatronContact{
		PatronID:  patronID,
		Email:     req.Email,
		Phone:     req.Phone,
		UpdatedAt: timestampOrNow(req.UpdatedAt),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.loadPatron(ctx, patronID)
}

func (h *Handler) ErasePatronContact(ctx context.Context, params ogen.ErasePatronContactParams) error {
	patronID, err := canonicalUUID(params.PatronId)
	if err != nil {
		return err
	}
	return h.commands.Dispatch(ctx, publiccommands.ErasePatronContact{
		PatronID: patronID,
		ErasedAt: timestampOrNow(params.ErasedAt),
	})
}

func (h *Handler) ClearPatronSuspension(ctx context.Context, params ogen.ClearPatronSuspensionParams) error {
	patronID, err := canonicalUUID(params.PatronId)
	if err != nil {
		return err
	}
	return h.commands.Dispatch(ctx, publiccommands.ClearPatronSuspension{
		PatronID:  patronID,
		ClearedAt: timestampOrNow(params.ClearedAt),
	})
}

func (h *Handler) GetPatron(ctx context.Context, params ogen.GetPatronParams) (*ogen.Patron, error) {
	patronID, err := canonicalUUID(params.PatronId)
	if err != nil {
		return nil, err
	}
	return h.loadPatron(ctx, patronID)
}

func (h *Handler) FindPatronsByEmail(ctx context.Context, params ogen.FindPatronsByEmailParams) (*ogen.PatronList, error) {
	view, err := query.Execute[publicqueries.PatronListView](ctx, h.queries, publicqueries.FindPatronsByEmail{Email: params.Email})
	if err != nil {
		return nil, err
	}
	items := make([]ogen.Patron, 0, len(view.Items))
	for _, item := range view.Items {
		items = append(items, patronResponse(item))
	}
	return &ogen.PatronList{Items: items}, nil
}

func (h *Handler) loadPatron(ctx context.Context, patronID string) (*ogen.Patron, error) {
	view, err := query.Execute[publicqueries.PatronView](ctx, h.queries, publicqueries.GetPatron{PatronID: patronID})
	if err != nil {
		return nil, err
	}
	response := patronResponse(view)
	return &response, nil
}

func patronResponse(view publicqueries.PatronView) ogen.Patron {
	response := ogen.Patron{
		PatronID:      view.PatronID,
		FullName:      view.FullName,
		Email:         view.Email,
		Phone:         view.Phone,
		ContactErased: view.ContactErased,
		Suspended:     view.Suspended,
		SuspendedAt:   ogen.NilDateTime{Null: true},
		RegisteredAt:  view.RegisteredAt,
		UpdatedAt:     view.UpdatedAt,
	}
	if view.SuspendedAt != nil {
		response.SuspendedAt = ogen.NewNilDateTime(*view.SuspendedAt)
	}
	return response
}
