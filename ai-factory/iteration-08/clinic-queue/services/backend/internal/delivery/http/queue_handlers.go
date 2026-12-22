package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	receptionqueries "clinic-queue/backend/internal/component/reception/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// CheckInPatient dispatches CheckInPatient to the command bus.
func (h *Handler) CheckInPatient(
	ctx context.Context,
	req *ogenapi.CheckInPatientRequest,
	params ogenapi.CheckInPatientParams,
) (ogenapi.CheckInPatientRes, error) {
	cmd := receptioncommands.CheckInPatient{
		QueueEntryID: params.QueueEntryId,
		PatientID:    req.PatientID,
		DisplayName:  req.DisplayName,
		Reason:       req.Reason.Or(""),
		CheckedInAt:  h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.CheckInPatientNoContent{}, nil
}

// CallNextPatient dispatches CallNextPatient to the command bus.
func (h *Handler) CallNextPatient(
	ctx context.Context,
	req *ogenapi.CallNextPatientRequest,
	params ogenapi.CallNextPatientParams,
) (ogenapi.CallNextPatientRes, error) {
	cmd := receptioncommands.CallNextPatient{
		QueueEntryID: params.QueueEntryId,
		PatientID:    req.PatientID,
		Room:         req.Room,
		DisplayName:  req.DisplayName,
		CalledAt:     h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.CallNextPatientNoContent{}, nil
}

// CancelCheckIn dispatches CancelCheckIn to the command bus.
func (h *Handler) CancelCheckIn(
	ctx context.Context,
	params ogenapi.CancelCheckInParams,
) (ogenapi.CancelCheckInRes, error) {
	cmd := receptioncommands.CancelCheckIn{QueueEntryID: params.QueueEntryId, CancelledAt: h.clock().UTC()}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.CancelCheckInNoContent{}, nil
}

// MarkNoShow dispatches MarkNoShow to the command bus.
func (h *Handler) MarkNoShow(
	ctx context.Context,
	params ogenapi.MarkNoShowParams,
) (ogenapi.MarkNoShowRes, error) {
	cmd := receptioncommands.MarkNoShow{QueueEntryID: params.QueueEntryId, MarkedAt: h.clock().UTC()}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.MarkNoShowNoContent{}, nil
}

// ListQueueEntries executes the queue listing query.
func (h *Handler) ListQueueEntries(
	ctx context.Context,
	params ogenapi.ListQueueEntriesParams,
) (ogenapi.ListQueueEntriesRes, error) {
	entries, err := query.Execute[[]receptionqueries.QueueEntrySummary](
		ctx,
		h.queries,
		receptionqueries.ListQueueEntries{PatientID: params.PatientID.Or("")},
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	items := make([]ogenapi.QueueEntrySummary, 0, len(entries))
	for _, entry := range entries {
		items = append(items, ogenapi.QueueEntrySummary{
			QueueEntryID: entry.QueueEntryID,
			PatientID:    entry.PatientID,
			DisplayName:  entry.DisplayName,
			Reason:       entry.Reason,
			Room:         entry.Room,
			Status:       entry.Status,
		})
	}
	return &ogenapi.QueueEntryList{Items: items}, nil
}
