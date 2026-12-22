package http

import (
	"context"
	"fmt"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// CheckoutCopy handles POST /v1/copies/{copyId}/checkouts.
func (h *httpHandler) CheckoutCopy(
	ctx context.Context,
	req *api.CheckoutCopyRequest,
	params api.CheckoutCopyParams,
) (*api.CatalogEntry, error) {
	if req == nil {
		return nil, fmt.Errorf("checkout copy request is required")
	}
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	copyID := params.CopyId.String()
	checkedOutAt := h.clock().UTC()
	if req.CheckedOutAt.IsSet() {
		checkedOutAt = req.CheckedOutAt.Value.UTC()
	}
	if err := h.commandBus.Dispatch(ctx, commands.CheckoutCopy{
		CopyID:       copyID,
		PatronID:     principal.SubjectID,
		CheckoutRef:  req.CheckoutRef,
		CheckedOutAt: checkedOutAt,
	}); err != nil {
		return nil, err
	}
	entry, err := query.Execute[queries.CatalogEntry](ctx, h.queryBus, queries.GetCatalogEntry{CopyID: copyID})
	if err != nil {
		return nil, err
	}
	return catalogEntryToAPI(entry)
}

// ReturnCopy handles POST /v1/copies/{copyId}/returns.
func (h *httpHandler) ReturnCopy(
	ctx context.Context,
	req *api.ReturnCopyRequest,
	params api.ReturnCopyParams,
) (*api.CatalogEntry, error) {
	if req == nil {
		return nil, fmt.Errorf("return copy request is required")
	}
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	copyID := params.CopyId.String()
	returnedAt := h.clock().UTC()
	if req.ReturnedAt.IsSet() {
		returnedAt = req.ReturnedAt.Value.UTC()
	}
	if err := h.commandBus.Dispatch(ctx, commands.ReturnCopy{
		CopyID:     copyID,
		PatronID:   principal.SubjectID,
		ReturnRef:  req.ReturnRef,
		ReturnedAt: returnedAt,
	}); err != nil {
		return nil, err
	}
	entry, err := query.Execute[queries.CatalogEntry](ctx, h.queryBus, queries.GetCatalogEntry{CopyID: copyID})
	if err != nil {
		return nil, err
	}
	return catalogEntryToAPI(entry)
}
