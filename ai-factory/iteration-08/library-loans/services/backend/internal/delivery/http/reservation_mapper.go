package http

import (
	"fmt"

	"uuid"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

func reservationEntryToAPI(entry queries.ReservationEntry) (*api.ReservationEntry, error) {
	reservationID, err := uuid.Parse(entry.ReservationID)
	if err != nil {
		return nil, fmt.Errorf("parse reservation_id %q: %w", entry.ReservationID, err)
	}
	copyID, err := uuid.Parse(entry.CopyID)
	if err != nil {
		return nil, fmt.Errorf("parse copy_id %q: %w", entry.CopyID, err)
	}
	patronID, err := uuid.Parse(entry.PatronID)
	if err != nil {
		return nil, fmt.Errorf("parse patron_id %q: %w", entry.PatronID, err)
	}
	var status api.ReservationEntryStatus
	switch entry.Status {
	case "queued":
		status = api.ReservationEntryStatusQueued
	case "ready":
		status = api.ReservationEntryStatusReady
	case "claimed":
		status = api.ReservationEntryStatusClaimed
	case "cancelled":
		status = api.ReservationEntryStatusCancelled
	default:
		return nil, fmt.Errorf("unexpected reservation status %q", entry.Status)
	}
	return &api.ReservationEntry{
		ReservationId: reservationID,
		CopyId:        copyID,
		PatronId:      patronID,
		Status:        status,
		QueuePosition: entry.QueuePosition,
		ReservedAt:    entry.ReservedAt.UTC(),
		UpdatedAt:     entry.UpdatedAt.UTC(),
	}, nil
}
