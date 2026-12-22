package http

import (
	"fmt"

	"uuid"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

func lateFeeEntryToAPI(entry queries.LateFeeEntry) (*api.LateFeeEntry, error) {
	feeID, err := uuid.Parse(entry.FeeID)
	if err != nil {
		return nil, fmt.Errorf("parse fee_id %q: %w", entry.FeeID, err)
	}
	copyID, err := uuid.Parse(entry.CopyID)
	if err != nil {
		return nil, fmt.Errorf("parse copy_id %q: %w", entry.CopyID, err)
	}
	patronID, err := uuid.Parse(entry.PatronID)
	if err != nil {
		return nil, fmt.Errorf("parse patron_id %q: %w", entry.PatronID, err)
	}
	return &api.LateFeeEntry{
		FeeId:       feeID,
		CopyId:      copyID,
		PatronId:    patronID,
		ReturnRef:   entry.ReturnRef,
		DaysLate:    entry.DaysLate,
		AmountCents: entry.AmountCents,
		AssessedAt:  entry.AssessedAt.UTC(),
	}, nil
}

func patronLateFeeSummaryToAPI(summary queries.PatronLateFeeSummary) (*api.PatronLateFeeSummary, error) {
	patronID, err := uuid.Parse(summary.PatronID)
	if err != nil {
		return nil, fmt.Errorf("parse patron_id %q: %w", summary.PatronID, err)
	}
	out := &api.PatronLateFeeSummary{
		PatronId:         patronID,
		FeeCount:         summary.FeeCount,
		TotalAmountCents: summary.TotalAmountCents,
	}
	if summary.LastAssessedAt != nil && !summary.LastAssessedAt.IsZero() {
		out.LastAssessedAt = api.NewOptDateTime(summary.LastAssessedAt.UTC())
	}
	return out, nil
}
