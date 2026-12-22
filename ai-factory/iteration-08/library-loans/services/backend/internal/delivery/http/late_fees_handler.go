package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// ListLateFees handles GET /v1/late-fees.
func (h *httpHandler) ListLateFees(ctx context.Context) (*api.ListLateFeesResponse, error) {
	result, err := query.Execute[queries.ListLateFeesResult](ctx, h.queryBus, queries.ListLateFees{})
	if err != nil {
		return nil, err
	}
	fees := make([]api.LateFeeEntry, 0, len(result.Fees))
	for _, fee := range result.Fees {
		mapped, mapErr := lateFeeEntryToAPI(fee)
		if mapErr != nil {
			return nil, mapErr
		}
		fees = append(fees, *mapped)
	}
	return &api.ListLateFeesResponse{Fees: fees}, nil
}

// GetLateFee handles GET /v1/late-fees/{feeId}.
func (h *httpHandler) GetLateFee(ctx context.Context, params api.GetLateFeeParams) (api.GetLateFeeRes, error) {
	entry, err := query.Execute[queries.LateFeeEntry](ctx, h.queryBus, queries.GetLateFee{FeeID: params.FeeId.String()})
	if err != nil {
		return nil, err
	}
	return lateFeeEntryToAPI(entry)
}

// GetPatronLateFeeSummary handles GET /v1/patrons/{patronId}/late-fee-summary.
func (h *httpHandler) GetPatronLateFeeSummary(
	ctx context.Context,
	params api.GetPatronLateFeeSummaryParams,
) (*api.PatronLateFeeSummary, error) {
	summary, err := query.Execute[queries.PatronLateFeeSummary](
		ctx,
		h.queryBus,
		queries.GetPatronLateFeeSummary{PatronID: params.PatronId.String()},
	)
	if err != nil {
		return nil, err
	}
	return patronLateFeeSummaryToAPI(summary)
}
