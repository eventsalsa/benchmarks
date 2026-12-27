package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	commandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
	queriesv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v2"
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

// CheckInPatient handles POST /v1/queues/{queueId}/entries.
func (h *APIHandler) CheckInPatient(ctx context.Context, req *openapi.CheckInRequest, params openapi.CheckInPatientParams) (openapi.CheckInPatientRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok || principal.Role == "" {
		return (*openapi.CheckInPatientUnauthorized)(ptr(errResp("unauthorized", "authentication required"))), nil
	}
	entryID := uuid.New()
	if req.EntryID.Set {
		entryID = req.EntryID.Value
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv2.CheckInPatient{
		QueueId:          params.QueueId,
		EntryId:          entryID.String(),
		PatientId:        req.PatientID.String(),
		Priority:         string(req.Priority),
		CheckedInAt:      timestamppb.New(time.Now().UTC()),
		InitiatedByKiosk: principal.Role == auth.RoleKiosk,
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrUnauthorized):
			return (*openapi.CheckInPatientForbidden)(ptr(errResp("forbidden", "access denied"))), nil
		case errors.Is(err, recpublic.ErrConflict), errors.Is(err, recpublic.ErrInactive):
			return (*openapi.CheckInPatientConflict)(ptr(errResp("conflict", "check-in rejected"))), nil
		default:
			return (*openapi.CheckInPatientBadRequest)(ptr(errResp("invalid_request", "invalid check-in request"))), nil
		}
	}
	return &openapi.CheckInResponse{
		QueueID: params.QueueId,
		EntryID: entryID,
	}, nil
}

// EscalateQueueEntryPriority handles POST /v1/queues/{queueId}/entries/{entryId}/escalate.
func (h *APIHandler) EscalateQueueEntryPriority(ctx context.Context, req *openapi.EscalateQueueEntryPriorityRequest, params openapi.EscalateQueueEntryPriorityParams) (openapi.EscalateQueueEntryPriorityRes, error) {
	err := h.cmdBus.Dispatch(ctx, &commandsv2.EscalateQueueEntryPriority{
		QueueId:     params.QueueId,
		EntryId:     params.EntryId.String(),
		NewPriority: string(req.NewPriority),
		Reason:      req.Reason,
		EscalatedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrNotFound):
			return (*openapi.EscalateQueueEntryPriorityNotFound)(ptr(errResp("not_found", "entry not found"))), nil
		case errors.Is(err, recpublic.ErrConflict):
			return (*openapi.EscalateQueueEntryPriorityConflict)(ptr(errResp("conflict", "entry not waiting"))), nil
		default:
			return (*openapi.EscalateQueueEntryPriorityBadRequest)(ptr(errResp("invalid_request", "invalid escalation request"))), nil
		}
	}
	return &openapi.EscalateQueueEntryPriorityNoContent{}, nil
}

// ListQueueBoard handles GET /v1/queues/{queueId}/board.
func (h *APIHandler) ListQueueBoard(ctx context.Context, params openapi.ListQueueBoardParams) (openapi.ListQueueBoardRes, error) {
	view, err := query.Execute[*queriesv2.QueueBoardView](ctx, h.queryBus, &queriesv2.ListQueueBoard{
		QueueId:      params.QueueId,
		StatusFilter: params.Status.Value,
		Limit:        params.Limit.Value,
		Offset:       params.Offset.Value,
	})
	if err != nil {
		return (*openapi.ListQueueBoardBadRequest)(ptr(errResp("invalid_request", "invalid query"))), nil
	}
	entries := make([]openapi.QueueEntryResponse, 0, len(view.GetEntries()))
	for _, e := range view.GetEntries() {
		if mapped, ok := toQueueEntryResponse(e); ok {
			entries = append(entries, mapped)
		}
	}
	return &openapi.QueueBoardResponse{
		QueueID: view.GetQueueId(),
		Entries: entries,
		Total:   view.GetTotal(),
	}, nil
}

// GetQueueEntry handles GET /v1/queues/{queueId}/entries/{entryId}.
func (h *APIHandler) GetQueueEntry(ctx context.Context, params openapi.GetQueueEntryParams) (openapi.GetQueueEntryRes, error) {
	view, err := query.Execute[*queriesv2.QueueEntryView](ctx, h.queryBus, &queriesv2.GetQueueEntry{
		QueueId: params.QueueId,
		EntryId: params.EntryId.String(),
	})
	if err != nil {
		return (*openapi.GetQueueEntryNotFound)(ptr(errResp("not_found", "entry not found"))), nil
	}
	resp, ok := toQueueEntryResponse(view)
	if !ok {
		return (*openapi.GetQueueEntryNotFound)(ptr(errResp("not_found", "entry not found"))), nil
	}
	return &resp, nil
}

// CallNextPatient handles POST /v1/queues/{queueId}/call-next.
func (h *APIHandler) CallNextPatient(ctx context.Context, req *openapi.CallNextRequest, params openapi.CallNextPatientParams) (openapi.CallNextPatientRes, error) {
	err := h.cmdBus.Dispatch(ctx, &commandsv1.CallNextPatient{
		QueueId:  params.QueueId,
		RoomCode: req.RoomCode,
		CalledAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrConflict) {
			return (*openapi.CallNextPatientConflict)(ptr(errResp("conflict", "no waiting patients"))), nil
		}
		return (*openapi.CallNextPatientBadRequest)(ptr(errResp("invalid_request", "invalid room code"))), nil
	}
	return &openapi.CallNextPatientNoContent{}, nil
}

// CancelQueueEntry handles POST /v1/queues/{queueId}/entries/{entryId}/cancel.
func (h *APIHandler) CancelQueueEntry(ctx context.Context, req openapi.OptCancelQueueEntryRequest, params openapi.CancelQueueEntryParams) (openapi.CancelQueueEntryRes, error) {
	reason := "cancelled"
	if req.Set && req.Value.Reason.Set {
		reason = req.Value.Reason.Value
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.CancelQueueEntry{
		QueueId:     params.QueueId,
		EntryId:     params.EntryId.String(),
		Reason:      reason,
		CancelledAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrNotFound) {
			return (*openapi.CancelQueueEntryNotFound)(ptr(errResp("not_found", "entry not found"))), nil
		}
		return (*openapi.CancelQueueEntryConflict)(ptr(errResp("conflict", "entry cannot be cancelled"))), nil
	}
	return &openapi.CancelQueueEntryNoContent{}, nil
}

// RecordNoShow handles POST /v1/queues/{queueId}/entries/{entryId}/no-show.
func (h *APIHandler) RecordNoShow(ctx context.Context, params openapi.RecordNoShowParams) (openapi.RecordNoShowRes, error) {
	err := h.cmdBus.Dispatch(ctx, &commandsv1.RecordNoShow{
		QueueId:  params.QueueId,
		EntryId:  params.EntryId.String(),
		MarkedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrNotFound) {
			return (*openapi.RecordNoShowNotFound)(ptr(errResp("not_found", "entry not found"))), nil
		}
		return (*openapi.RecordNoShowConflict)(ptr(errResp("conflict", "entry not called"))), nil
	}
	return &openapi.RecordNoShowNoContent{}, nil
}

func toQueueEntryResponse(e *queriesv2.QueueEntryView) (openapi.QueueEntryResponse, bool) {
	eid, err1 := uuid.Parse(e.GetEntryId())
	pid, err2 := uuid.Parse(e.GetPatientId())
	if err1 != nil || err2 != nil {
		return openapi.QueueEntryResponse{}, false
	}
	resp := openapi.QueueEntryResponse{
		QueueID:           e.GetQueueId(),
		EntryID:           eid,
		PatientID:         pid,
		TicketNumber:      e.GetTicketNumber(),
		Priority:          e.GetPriority(),
		EscalationReason:  optNilString(e.EscalationReason),
		Status:            e.GetStatus(),
		RoomCode:          optNilString(e.RoomCode),
		ReferralRequested: e.GetReferralRequested(),
		ReferralSpecialty: optNilString(e.ReferralSpecialty),
		CheckedInAt:       e.GetCheckedInAt().AsTime().UTC(),
		CalledAt:          optNilDateTimeNull(),
		ClosedAt:          optNilDateTimeNull(),
	}
	if e.GetCalledAt() != nil {
		resp.CalledAt = openapi.NewOptNilDateTime(e.GetCalledAt().AsTime().UTC())
	}
	if e.GetClosedAt() != nil {
		resp.ClosedAt = openapi.NewOptNilDateTime(e.GetClosedAt().AsTime().UTC())
	}
	return resp, true
}
