package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	receptionCommands "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func (h *Handler) CheckInPatient(ctx context.Context, req *gen.CheckInPatientRequest) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.CheckInPatientV1{
		EntryID:      req.EntryID,
		PatientID:    req.PatientID,
		QueueNumber:  req.QueueNumber,
		TriageReason: req.TriageReason,
		Priority:     string(req.Priority),
		CheckedInAt:  time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: req.EntryID}, nil
}

func (h *Handler) ListQueue(ctx context.Context) ([]gen.QueueEntryResponse, error) {
	items, err := query.Execute[[]receptionQueries.QueueEntryDTO](ctx, h.queryBus, receptionQueries.ListQueueV1{})
	if err != nil {
		return nil, err
	}
	out := make([]gen.QueueEntryResponse, len(items))
	for i, dto := range items {
		out[i] = toQueueEntryResponse(dto)
	}
	return out, nil
}

func (h *Handler) GetQueueEntry(ctx context.Context, params gen.GetQueueEntryParams) (*gen.QueueEntryResponse, error) {
	dto, err := query.Execute[receptionQueries.QueueEntryDTO](ctx, h.queryBus, receptionQueries.GetQueueEntryV1{
		EntryID: params.EntryId,
	})
	if err != nil {
		return nil, err
	}
	resp := toQueueEntryResponse(dto)
	return &resp, nil
}

func (h *Handler) CallPatient(ctx context.Context, req *gen.CallPatientRequest, params gen.CallPatientParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.CallPatientV1{
		EntryID:  params.EntryId,
		Room:     req.Room,
		CalledAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.EntryId}, nil
}

func (h *Handler) CancelQueueEntry(ctx context.Context, req *gen.CancelQueueEntryRequest, params gen.CancelQueueEntryParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.CancelQueueEntryV1{
		EntryID:     params.EntryId,
		Reason:      req.Reason,
		CancelledAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.EntryId}, nil
}

func (h *Handler) MarkNoShow(ctx context.Context, params gen.MarkNoShowParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.MarkNoShowV1{
		EntryID:  params.EntryId,
		MarkedAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.EntryId}, nil
}

func toQueueEntryResponse(dto receptionQueries.QueueEntryDTO) gen.QueueEntryResponse {
	return gen.QueueEntryResponse{
		EntryID:        dto.EntryID,
		PatientID:      dto.PatientID,
		QueueNumber:    dto.QueueNumber,
		TriageReason:   dto.TriageReason,
		Priority:       dto.Priority,
		Status:         dto.Status,
		Room:           gen.NewOptString(dto.Room),
		ConsultationID: gen.NewOptString(dto.ConsultationID),
		CancelReason:   gen.NewOptString(dto.CancelReason),
		CheckedInAt:    dto.CheckedInAt,
		CalledAt:       optNilDateTime(dto.CalledAt),
		CompletedAt:    optNilDateTime(dto.CompletedAt),
	}
}
