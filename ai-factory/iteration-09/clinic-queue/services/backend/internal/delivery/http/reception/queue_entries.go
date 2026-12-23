package reception

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
	publicqueries "clinicqueue.dev/backend/internal/component/reception/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/reception/ogen"
)

func (h *Handler) CheckInPatient(ctx context.Context, req *ogen.CheckInRequest) (ogen.CheckInPatientRes, error) {
	rawQueueEntryID := req.QueueEntryId.Or("")
	queueEntryID := strings.TrimSpace(rawQueueEntryID)
	if rawQueueEntryID == "" {
		queueEntryID = uuid.NewString()
	}
	patientID := strings.TrimSpace(req.PatientId)
	locationID := strings.TrimSpace(req.LocationId)
	now := h.now()
	err := h.commands.Dispatch(ctx, publiccommands.CheckInPatient{
		QueueEntryID: queueEntryID,
		PatientID:    patientID,
		LocationID:   locationID,
		TicketNumber: req.TicketNumber,
		CheckedInAt:  now,
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.QueueEntryResponse{
		QueueEntryId: queueEntryID,
		PatientId:    patientID,
		LocationId:   locationID,
		TicketNumber: req.TicketNumber,
		Status:       "Waiting",
		Priority:     "routine",
		CheckedInAt:  now,
	}, nil
}

func (h *Handler) ListQueueEntries(ctx context.Context, params ogen.ListQueueEntriesParams) (ogen.ListQueueEntriesRes, error) {
	items, err := query.Execute[[]publicqueries.QueueEntryView](ctx, h.queries, publicqueries.ListQueueEntries{
		LocationID: params.LocationId.Or(""),
		Status:     params.Status.Or(""),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	entries := make([]ogen.QueueEntryResponse, 0, len(items))
	for _, item := range items {
		entries = append(entries, *queueEntryResponse(item))
	}
	return &ogen.QueueListResponse{Entries: entries}, nil
}

func (h *Handler) CallPatient(ctx context.Context, request ogen.OptCallPatientRequest, params ogen.CallPatientParams) (ogen.CallPatientRes, error) {
	priority := ""
	if body, ok := request.Get(); ok {
		priority = body.Priority.Or("")
	}
	err := h.commands.Dispatch(ctx, publiccommands.CallPatient{
		QueueEntryID: params.QueueEntryId,
		CalledAt:     h.now(),
		Priority:     priority,
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.CallPatientNoContent{}, nil
}

func (h *Handler) CancelQueueEntry(ctx context.Context, params ogen.CancelQueueEntryParams) (ogen.CancelQueueEntryRes, error) {
	err := h.commands.Dispatch(ctx, publiccommands.CancelQueueEntry{QueueEntryID: params.QueueEntryId, CancelledAt: h.now()})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.CancelQueueEntryNoContent{}, nil
}

func (h *Handler) MarkQueueEntryNoShow(ctx context.Context, params ogen.MarkQueueEntryNoShowParams) (ogen.MarkQueueEntryNoShowRes, error) {
	err := h.commands.Dispatch(ctx, publiccommands.MarkQueueEntryNoShow{QueueEntryID: params.QueueEntryId, MarkedAt: h.now()})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return &ogen.MarkQueueEntryNoShowNoContent{}, nil
}

func queueEntryResponse(view publicqueries.QueueEntryView) *ogen.QueueEntryResponse {
	resp := &ogen.QueueEntryResponse{
		QueueEntryId: view.QueueEntryID,
		PatientId:    view.PatientID,
		LocationId:   view.LocationID,
		TicketNumber: view.TicketNumber,
		Status:       view.Status,
		Priority:     view.Priority,
		CheckedInAt:  view.CheckedInAt,
	}
	if view.CalledAt != nil {
		resp.CalledAt = ogen.NewOptNilDateTime(*view.CalledAt)
	}
	if view.CancelledAt != nil {
		resp.CancelledAt = ogen.NewOptNilDateTime(*view.CancelledAt)
	}
	if view.NoShowAt != nil {
		resp.NoShowAt = ogen.NewOptNilDateTime(*view.NoShowAt)
	}
	return resp
}
