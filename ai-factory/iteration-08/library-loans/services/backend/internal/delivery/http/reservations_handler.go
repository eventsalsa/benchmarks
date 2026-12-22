package http

import (
	"context"
	"fmt"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
	"example.com/library-loans/services/backend/internal/delivery/http/api"
)

// ReserveCopy handles POST /v1/copies/{copyId}/reservations.
func (h *httpHandler) ReserveCopy(
	ctx context.Context,
	req *api.ReserveCopyRequest,
	params api.ReserveCopyParams,
) (*api.ReservationEntry, error) {
	if req == nil {
		return nil, fmt.Errorf("reserve copy request is required")
	}
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	copyID := params.CopyId.String()
	reservationID := req.ReservationId.String()
	reservedAt := h.clock().UTC()
	if req.ReservedAt.IsSet() {
		reservedAt = req.ReservedAt.Value.UTC()
	}
	if err := h.commandBus.Dispatch(ctx, commands.ReserveCopy{
		CopyID:        copyID,
		ReservationID: reservationID,
		PatronID:      principal.SubjectID,
		ReservedAt:    reservedAt,
	}); err != nil {
		return nil, err
	}
	return h.findReservation(ctx, copyID, reservationID)
}

// CancelReservation handles DELETE /v1/copies/{copyId}/reservations/{reservationId}.
func (h *httpHandler) CancelReservation(
	ctx context.Context,
	params api.CancelReservationParams,
) (*api.ReservationEntry, error) {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthorized
	}
	copyID := params.CopyId.String()
	reservationID := params.ReservationId.String()
	if err := h.commandBus.Dispatch(ctx, commands.CancelReservation{
		CopyID:        copyID,
		ReservationID: reservationID,
		PatronID:      principal.SubjectID,
		CancelledAt:   h.clock().UTC(),
	}); err != nil {
		return nil, err
	}
	return h.findReservation(ctx, copyID, reservationID)
}

// ListReservations handles GET /v1/copies/{copyId}/reservations.
func (h *httpHandler) ListReservations(
	ctx context.Context,
	params api.ListReservationsParams,
) (*api.ListReservationsResponse, error) {
	result, err := query.Execute[queries.ListReservationsResult](ctx, h.queryBus, queries.ListReservations{
		CopyID: params.CopyId.String(),
	})
	if err != nil {
		return nil, err
	}
	reservations := make([]api.ReservationEntry, 0, len(result.Reservations))
	for _, entry := range result.Reservations {
		mapped, mapErr := reservationEntryToAPI(entry)
		if mapErr != nil {
			return nil, mapErr
		}
		reservations = append(reservations, *mapped)
	}
	return &api.ListReservationsResponse{Reservations: reservations}, nil
}

func (h *httpHandler) findReservation(ctx context.Context, copyID, reservationID string) (*api.ReservationEntry, error) {
	result, err := query.Execute[queries.ListReservationsResult](ctx, h.queryBus, queries.ListReservations{
		CopyID: copyID,
	})
	if err != nil {
		return nil, err
	}
	for _, entry := range result.Reservations {
		if entry.ReservationID == reservationID {
			return reservationEntryToAPI(entry)
		}
	}
	return nil, fmt.Errorf("reservation %s not found after command", reservationID)
}
