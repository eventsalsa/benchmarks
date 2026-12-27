package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// CheckInPatient checks an active patient into the queue.
func (h *Handler) CheckInPatient(ctx context.Context, req *oas.CheckInPatientRequest) (oas.CheckInPatientRes, error) {
	queueEntryID := uuid.New()
	clinicDay := ""
	if req.ClinicDay.Set {
		clinicDay = req.ClinicDay.Value
	}
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CheckInPatient{
		QueueEntryId: queueEntryID.String(),
		PatientId:    req.PatientID.String(),
		ClinicDay:    clinicDay,
		Priority:     req.Priority,
		CheckedInAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrForbidden):
			return (*oas.CheckInPatientForbidden)(ptrErr("forbidden", "request rejected")), nil
		case errors.Is(err, recpublic.ErrNotFound):
			return (*oas.CheckInPatientNotFound)(ptrErr("not_found", "request rejected")), nil
		case errors.Is(err, recpublic.ErrConflict):
			return (*oas.CheckInPatientConflict)(ptrErr("conflict", "request rejected")), nil
		case errors.Is(err, recpublic.ErrInvalidInput):
			return (*oas.CheckInPatientUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.QueueEntryIDResponse{QueueEntryID: queueEntryID}, nil
}

// EscalateQueueEntryPriority escalates a waiting queue entry's priority upward.
func (h *Handler) EscalateQueueEntryPriority(
	ctx context.Context,
	req *oas.EscalateQueueEntryPriorityRequest,
	params oas.EscalateQueueEntryPriorityParams,
) (oas.EscalateQueueEntryPriorityRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.EscalateQueueEntryPriority{
		QueueEntryId: params.QueueEntryID.String(),
		NewPriority:  req.NewPriority,
		Reason:       req.Reason,
		EscalatedBy:  principal.Subject,
		EscalatedAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrNotFound):
			return (*oas.EscalateQueueEntryPriorityNotFound)(ptrErr("not_found", "resource not found")), nil
		case errors.Is(err, recpublic.ErrConflict):
			return (*oas.EscalateQueueEntryPriorityConflict)(ptrErr("conflict", "request rejected")), nil
		case errors.Is(err, recpublic.ErrInvalidInput):
			return (*oas.EscalateQueueEntryPriorityUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		case errors.Is(err, recpublic.ErrForbidden):
			return (*oas.EscalateQueueEntryPriorityForbidden)(ptrErr("forbidden", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.QueueEntryIDResponse{QueueEntryID: params.QueueEntryID}, nil
}

// ListQueueBoard lists queue entries ordered by triage priority, checked_in_at, and queue_number.
func (h *Handler) ListQueueBoard(ctx context.Context, params oas.ListQueueBoardParams) (oas.ListQueueBoardRes, error) {
	limit := int32(pagination.DefaultPageSize)
	if params.Limit.Set {
		limit = safeInt32(params.Limit.Value)
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = safeInt32(params.Offset.Value)
	}
	clinicDay := ""
	if params.ClinicDay.Set {
		clinicDay = params.ClinicDay.Value
	}
	var status *string
	if params.Status.Set {
		v := params.Status.Value
		status = &v
	}
	res, err := query.Execute[*receptionqueriesv1.QueueBoard](ctx, h.queryBus, &receptionqueriesv1.ListQueueBoard{
		ClinicDay: clinicDay,
		Status:    status,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrInvalidInput) {
			return (*oas.ListQueueBoardBadRequest)(ptrErr("bad_request", "invalid query")), nil
		}
		return nil, err
	}
	items := make([]oas.QueueEntryViewResponse, 0, len(res.GetItems()))
	for _, r := range res.GetItems() {
		qID, _ := uuid.Parse(r.GetQueueEntryId())
		pID, _ := uuid.Parse(r.GetPatientId())
		item := oas.QueueEntryViewResponse{
			QueueEntryID:                qID,
			PatientID:                   pID,
			ClinicDay:                   r.GetClinicDay(),
			QueueNumber:                 r.GetQueueNumber(),
			Priority:                    r.GetPriority(),
			Status:                      r.GetStatus(),
			CheckedInAt:                 r.GetCheckedInAt().AsTime().UTC(),
			SpecialistReferralRequested: r.GetSpecialistReferralRequested(),
		}
		if r.CalledBy != nil {
			item.CalledBy = oas.NewOptNilString(r.GetCalledBy())
		} else {
			item.CalledBy = oas.OptNilString{Null: true}
		}
		if r.CancelReason != nil {
			item.CancelReason = oas.NewOptNilString(r.GetCancelReason())
		} else {
			item.CancelReason = oas.OptNilString{Null: true}
		}
		if r.GetCalledAt() != nil && r.GetCalledAt().IsValid() {
			item.CalledAt = oas.NewOptNilDateTime(r.GetCalledAt().AsTime().UTC())
		} else {
			item.CalledAt = oas.OptNilDateTime{Null: true}
		}
		if r.GetCancelledAt() != nil && r.GetCancelledAt().IsValid() {
			item.CancelledAt = oas.NewOptNilDateTime(r.GetCancelledAt().AsTime().UTC())
		} else {
			item.CancelledAt = oas.OptNilDateTime{Null: true}
		}
		if r.GetMarkedNoShowAt() != nil && r.GetMarkedNoShowAt().IsValid() {
			item.MarkedNoShowAt = oas.NewOptNilDateTime(r.GetMarkedNoShowAt().AsTime().UTC())
		} else {
			item.MarkedNoShowAt = oas.OptNilDateTime{Null: true}
		}
		if r.ReferralSpecialty != nil {
			item.ReferralSpecialty = oas.NewOptNilString(r.GetReferralSpecialty())
		} else {
			item.ReferralSpecialty = oas.OptNilString{Null: true}
		}
		if r.GetReferralRequestedAt() != nil && r.GetReferralRequestedAt().IsValid() {
			item.ReferralRequestedAt = oas.NewOptNilDateTime(r.GetReferralRequestedAt().AsTime().UTC())
		} else {
			item.ReferralRequestedAt = oas.OptNilDateTime{Null: true}
		}
		if r.LastEscalatedFrom != nil {
			item.LastEscalatedFrom = oas.NewOptNilString(r.GetLastEscalatedFrom())
		} else {
			item.LastEscalatedFrom = oas.OptNilString{Null: true}
		}
		if r.LastEscalationReason != nil {
			item.LastEscalationReason = oas.NewOptNilString(r.GetLastEscalationReason())
		} else {
			item.LastEscalationReason = oas.OptNilString{Null: true}
		}
		if r.LastEscalatedBy != nil {
			item.LastEscalatedBy = oas.NewOptNilString(r.GetLastEscalatedBy())
		} else {
			item.LastEscalatedBy = oas.OptNilString{Null: true}
		}
		if r.GetLastEscalatedAt() != nil && r.GetLastEscalatedAt().IsValid() {
			item.LastEscalatedAt = oas.NewOptNilDateTime(r.GetLastEscalatedAt().AsTime().UTC())
		} else {
			item.LastEscalatedAt = oas.OptNilDateTime{Null: true}
		}
		items = append(items, item)
	}
	return &oas.QueueBoardResponse{Items: items, Total: res.GetTotal()}, nil
}

// CallNextPatient calls the next waiting patient and resolves the exact called entry via query.Bus.
func (h *Handler) CallNextPatient(ctx context.Context, req oas.OptCallNextPatientRequest) (oas.CallNextPatientRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	clinicDay := ""
	if req.Set && req.Value.ClinicDay.Set {
		clinicDay = req.Value.ClinicDay.Value
	}
	// Truncate to microsecond precision to match PostgreSQL TIMESTAMPTZ deterministically.
	calledAt := time.Now().UTC().Truncate(time.Microsecond)
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CallNextPatient{
		ClinicDay: clinicDay,
		CalledBy:  principal.Subject,
		CalledAt:  timestamppb.New(calledAt),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrInvalidInput):
			return (*oas.CallNextPatientUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		case errors.Is(err, recpublic.ErrNotFound):
			return (*oas.CallNextPatientNotFound)(ptrErr("not_found", "resource not found")), nil
		default:
			return nil, err
		}
	}

	entry, qErr := query.Execute[*receptionqueriesv1.QueueEntryView](ctx, h.queryBus, &receptionqueriesv1.GetCalledQueueEntry{
		ClinicDay: clinicDay,
		CalledBy:  principal.Subject,
		CalledAt:  timestamppb.New(calledAt),
	})
	if qErr != nil {
		if errors.Is(qErr, recpublic.ErrNotFound) {
			return (*oas.CallNextPatientConflict)(ptrErr("conflict", "request rejected")), nil
		}
		return nil, qErr
	}
	id, _ := uuid.Parse(entry.GetQueueEntryId())
	return &oas.QueueEntryIDResponse{QueueEntryID: id}, nil
}

// CancelQueueEntry cancels a waiting or called queue entry.
func (h *Handler) CancelQueueEntry(ctx context.Context, req *oas.CancelQueueEntryRequest, params oas.CancelQueueEntryParams) (oas.CancelQueueEntryRes, error) {
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.CancelQueueEntry{
		QueueEntryId: params.QueueEntryID.String(),
		Reason:       req.Reason,
		CancelledAt:  timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, recpublic.ErrInvalidInput):
			return (*oas.CancelQueueEntryUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		case errors.Is(err, recpublic.ErrConflict):
			return (*oas.CancelQueueEntryConflict)(ptrErr("conflict", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.QueueEntryIDResponse{QueueEntryID: params.QueueEntryID}, nil
}

// MarkQueueEntryNoShow marks a called queue entry as no-show.
func (h *Handler) MarkQueueEntryNoShow(ctx context.Context, params oas.MarkQueueEntryNoShowParams) (oas.MarkQueueEntryNoShowRes, error) {
	err := h.cmdBus.Dispatch(ctx, &receptioncommandsv1.MarkQueueEntryNoShow{
		QueueEntryId: params.QueueEntryID.String(),
		MarkedAt:     timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, recpublic.ErrConflict) {
			return (*oas.MarkQueueEntryNoShowConflict)(ptrErr("conflict", "request rejected")), nil
		}
		return nil, err
	}
	return &oas.QueueEntryIDResponse{QueueEntryID: params.QueueEntryID}, nil
}
