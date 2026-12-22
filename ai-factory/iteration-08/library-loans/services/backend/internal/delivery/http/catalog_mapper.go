package http

import (
	"fmt"

	"uuid"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

func catalogEntryToAPI(entry queries.CatalogEntry) (*api.CatalogEntry, error) {
	copyID, err := uuid.Parse(entry.CopyID)
	if err != nil {
		return nil, fmt.Errorf("parse copy_id %q: %w", entry.CopyID, err)
	}
	var status api.CatalogEntryStatus
	switch entry.Status {
	case "available":
		status = api.CatalogEntryStatusAvailable
	case "checked_out":
		status = api.CatalogEntryStatusCheckedOut
	case "reserved":
		status = api.CatalogEntryStatusReserved
	default:
		return nil, fmt.Errorf("unexpected copy status %q", entry.Status)
	}
	out := &api.CatalogEntry{
		CopyId:            copyID,
		Isbn:              entry.ISBN,
		Title:             entry.Title,
		DailyLateFeeCents: entry.DailyLateFeeCents,
		MaxLoanDays:       entry.MaxLoanDays,
		Status:            status,
	}
	if entry.BorrowerPatronID != "" {
		borrowerID, err := uuid.Parse(entry.BorrowerPatronID)
		if err != nil {
			return nil, fmt.Errorf("parse borrower patron id %q: %w", entry.BorrowerPatronID, err)
		}
		out.BorrowerPatronId = api.NewOptUUID(borrowerID)
	}
	if entry.DueAt != nil {
		out.DueAt = api.NewOptDateTime(entry.DueAt.UTC())
	}
	return out, nil
}
