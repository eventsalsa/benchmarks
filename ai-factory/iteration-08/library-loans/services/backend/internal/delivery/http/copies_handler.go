package http

import (
	"context"
	"fmt"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// RegisterCopy handles POST /v1/copies.
func (h *httpHandler) RegisterCopy(ctx context.Context, req *api.RegisterCopyRequest) (*api.CatalogEntry, error) {
	if req == nil {
		return nil, fmt.Errorf("register copy request is required")
	}
	copyID := req.CopyId.String()
	if err := h.commandBus.Dispatch(ctx, commands.RegisterCopy{
		CopyID:            copyID,
		ISBN:              req.Isbn,
		Title:             req.Title,
		DailyLateFeeCents: req.DailyLateFeeCents,
		MaxLoanDays:       req.MaxLoanDays,
	}); err != nil {
		return nil, err
	}
	entry, err := query.Execute[queries.CatalogEntry](ctx, h.queryBus, queries.GetCatalogEntry{CopyID: copyID})
	if err != nil {
		return nil, err
	}
	return catalogEntryToAPI(entry)
}

// ListCatalog handles GET /v1/copies.
func (h *httpHandler) ListCatalog(ctx context.Context) (*api.ListCatalogResponse, error) {
	result, err := query.Execute[queries.ListCatalogResult](ctx, h.queryBus, queries.ListCatalog{})
	if err != nil {
		return nil, err
	}
	entries := make([]api.CatalogEntry, 0, len(result.Entries))
	for _, entry := range result.Entries {
		mapped, mapErr := catalogEntryToAPI(entry)
		if mapErr != nil {
			return nil, mapErr
		}
		entries = append(entries, *mapped)
	}
	return &api.ListCatalogResponse{Entries: entries}, nil
}

// GetCatalogEntry handles GET /v1/copies/{copyId}.
func (h *httpHandler) GetCatalogEntry(ctx context.Context, params api.GetCatalogEntryParams) (api.GetCatalogEntryRes, error) {
	entry, err := query.Execute[queries.CatalogEntry](ctx, h.queryBus, queries.GetCatalogEntry{CopyID: params.CopyId.String()})
	if err != nil {
		return nil, err
	}
	return catalogEntryToAPI(entry)
}
