package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	consultationscommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consultationsqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/oas"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// ListConsultationSummaries returns bounded consultation summaries.
func (h *Handler) ListConsultationSummaries(ctx context.Context, params oas.ListConsultationSummariesParams) (oas.ListConsultationSummariesRes, error) {
	limit := int32(pagination.DefaultPageSize)
	if params.Limit.Set {
		limit = safeInt32(params.Limit.Value)
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = safeInt32(params.Offset.Value)
	}
	var patientID, queueEntryID, status *string
	if params.PatientID.Set {
		v := params.PatientID.Value.String()
		patientID = &v
	}
	if params.QueueEntryID.Set {
		v := params.QueueEntryID.Value.String()
		queueEntryID = &v
	}
	if params.Status.Set {
		v := params.Status.Value
		status = &v
	}
	res, err := query.Execute[*consultationsqueriesv1.ConsultationSummaryList](ctx, h.queryBus, &consultationsqueriesv1.ListConsultationSummaries{
		PatientId:    patientID,
		QueueEntryId: queueEntryID,
		Status:       status,
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		if errors.Is(err, conpublic.ErrInvalidInput) {
			return (*oas.ListConsultationSummariesBadRequest)(ptrErr("bad_request", "invalid query")), nil
		}
		return nil, err
	}
	items := make([]oas.ConsultationSummaryResponse, 0, len(res.GetItems()))
	for _, r := range res.GetItems() {
		items = append(items, *toOASConsultationSummary(r))
	}
	return &oas.ConsultationSummaryListResponse{Items: items, Total: res.GetTotal()}, nil
}

// GetConsultationSummary returns a single consultation summary.
func (h *Handler) GetConsultationSummary(ctx context.Context, params oas.GetConsultationSummaryParams) (oas.GetConsultationSummaryRes, error) {
	res, err := query.Execute[*consultationsqueriesv1.ConsultationSummary](ctx, h.queryBus, &consultationsqueriesv1.GetConsultationSummary{
		ConsultationId: params.ConsultationID.String(),
	})
	if err != nil {
		if errors.Is(err, conpublic.ErrNotFound) {
			return (*oas.GetConsultationSummaryNotFound)(ptrErr("not_found", "resource not found")), nil
		}
		return nil, err
	}
	return toOASConsultationSummary(res), nil
}

// StartConsultation transitions an awaiting consultation to in_progress.
func (h *Handler) StartConsultation(ctx context.Context, params oas.StartConsultationParams) (oas.StartConsultationRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.StartConsultation{
		ConsultationId: params.ConsultationID.String(),
		ClinicianId:    principal.Subject,
		StartedAt:      timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, conpublic.ErrConflict) {
			return (*oas.StartConsultationConflict)(ptrErr("conflict", "request rejected")), nil
		}
		return nil, err
	}
	return &oas.ConsultationIDResponse{ConsultationID: params.ConsultationID}, nil
}

// RecordConsultationNote records an encrypted clinical note.
func (h *Handler) RecordConsultationNote(ctx context.Context, req *oas.RecordConsultationNoteRequest, params oas.RecordConsultationNoteParams) (oas.RecordConsultationNoteRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	noteID := uuid.New()
	err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.RecordConsultationNote{
		ConsultationId: params.ConsultationID.String(),
		NoteId:         noteID.String(),
		ClinicianId:    principal.Subject,
		NoteText:       req.NoteText,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrConflict), errors.Is(err, conpublic.ErrPersonalDataErased):
			return (*oas.RecordConsultationNoteConflict)(ptrErr("conflict", "request rejected")), nil
		case errors.Is(err, conpublic.ErrInvalidInput):
			return (*oas.RecordConsultationNoteUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.NoteIDResponse{NoteID: noteID}, nil
}

// ListConsultationNotes returns the ordered timeline of notes (redacted after erasure).
func (h *Handler) ListConsultationNotes(ctx context.Context, params oas.ListConsultationNotesParams) (oas.ListConsultationNotesRes, error) {
	limit := int32(pagination.DefaultPageSize)
	if params.Limit.Set {
		limit = safeInt32(params.Limit.Value)
	}
	offset := int32(0)
	if params.Offset.Set {
		offset = safeInt32(params.Offset.Value)
	}
	res, err := query.Execute[*consultationsqueriesv1.ConsultationNoteList](ctx, h.queryBus, &consultationsqueriesv1.ListConsultationNotes{
		ConsultationId: params.ConsultationID.String(),
		Limit:          limit,
		Offset:         offset,
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrNotFound):
			return (*oas.ListConsultationNotesNotFound)(ptrErr("not_found", "resource not found")), nil
		case errors.Is(err, conpublic.ErrInvalidInput):
			return (*oas.ListConsultationNotesBadRequest)(ptrErr("bad_request", "invalid query")), nil
		default:
			return nil, err
		}
	}
	items := make([]oas.ConsultationNoteViewResponse, 0, len(res.GetItems()))
	for _, r := range res.GetItems() {
		nID, _ := uuid.Parse(r.GetNoteId())
		cID, _ := uuid.Parse(r.GetConsultationId())
		item := oas.ConsultationNoteViewResponse{
			NoteID:         nID,
			ConsultationID: cID,
			ClinicianID:    r.GetClinicianId(),
			Redacted:       r.GetRedacted(),
			RecordedAt:     r.GetRecordedAt().AsTime().UTC(),
		}
		if r.NoteText != nil {
			item.NoteText = oas.NewOptNilString(r.GetNoteText())
		} else {
			item.NoteText = oas.OptNilString{Null: true}
		}
		items = append(items, item)
	}
	return &oas.ConsultationNoteListResponse{Items: items, Total: res.GetTotal()}, nil
}

// RecordConsultationOutcome records or updates the consultation outcome code and optional encrypted summary.
func (h *Handler) RecordConsultationOutcome(ctx context.Context, req *oas.RecordConsultationOutcomeRequest, params oas.RecordConsultationOutcomeParams) (oas.RecordConsultationOutcomeRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	var summary *string
	if req.OutcomeSummary.Set && !req.OutcomeSummary.Null {
		v := req.OutcomeSummary.Value
		summary = &v
	}
	err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.RecordConsultationOutcome{
		ConsultationId: params.ConsultationID.String(),
		ClinicianId:    principal.Subject,
		OutcomeCode:    req.OutcomeCode,
		OutcomeSummary: summary,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrConflict), errors.Is(err, conpublic.ErrPersonalDataErased):
			return (*oas.RecordConsultationOutcomeConflict)(ptrErr("conflict", "request rejected")), nil
		case errors.Is(err, conpublic.ErrInvalidInput):
			return (*oas.RecordConsultationOutcomeUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.ConsultationIDResponse{ConsultationID: params.ConsultationID}, nil
}

// CompleteConsultation completes an in-progress consultation with an outcome recorded.
func (h *Handler) CompleteConsultation(ctx context.Context, req oas.OptCompleteConsultationRequest, params oas.CompleteConsultationParams) (oas.CompleteConsultationRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok {
		return nil, ErrUnauthenticated
	}
	var refSpec, refNotes *string
	if req.Set {
		if req.Value.ReferralSpecialty.Set && !req.Value.ReferralSpecialty.Null {
			v := req.Value.ReferralSpecialty.Value
			refSpec = &v
		}
		if req.Value.ReferralNotes.Set && !req.Value.ReferralNotes.Null {
			v := req.Value.ReferralNotes.Value
			refNotes = &v
		}
	}
	err := h.cmdBus.Dispatch(ctx, &consultationscommandsv1.CompleteConsultation{
		ConsultationId:    params.ConsultationID.String(),
		ClinicianId:       principal.Subject,
		CompletedAt:       timestamppb.New(time.Now().UTC()),
		ReferralSpecialty: refSpec,
		ReferralNotes:     refNotes,
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrConflict), errors.Is(err, conpublic.ErrPersonalDataErased):
			return (*oas.CompleteConsultationConflict)(ptrErr("conflict", "request rejected")), nil
		case errors.Is(err, conpublic.ErrInvalidInput):
			return (*oas.CompleteConsultationUnprocessableEntity)(ptrErr("invalid_input", "request rejected")), nil
		default:
			return nil, err
		}
	}
	return &oas.ConsultationIDResponse{ConsultationID: params.ConsultationID}, nil
}

func toOASConsultationSummary(pb *consultationsqueriesv1.ConsultationSummary) *oas.ConsultationSummaryResponse {
	cID, _ := uuid.Parse(pb.GetConsultationId())
	qID, _ := uuid.Parse(pb.GetQueueEntryId())
	pID, _ := uuid.Parse(pb.GetPatientId())
	out := &oas.ConsultationSummaryResponse{
		ConsultationID:     cID,
		QueueEntryID:       qID,
		PatientID:          pID,
		Status:             pb.GetStatus(),
		CalledBy:           pb.GetCalledBy(),
		PersonalDataErased: pb.GetPersonalDataErased(),
		CalledAt:           pb.GetCalledAt().AsTime().UTC(),
	}
	if pb.TriagePriority != nil {
		out.TriagePriority = oas.NewOptNilString(pb.GetTriagePriority())
	} else {
		out.TriagePriority = oas.OptNilString{Null: true}
	}
	if pb.ClinicianId != nil {
		out.ClinicianID = oas.NewOptNilString(pb.GetClinicianId())
	} else {
		out.ClinicianID = oas.OptNilString{Null: true}
	}
	if pb.OutcomeCode != nil {
		out.OutcomeCode = oas.NewOptNilString(pb.GetOutcomeCode())
	} else {
		out.OutcomeCode = oas.OptNilString{Null: true}
	}
	if pb.OutcomeSummary != nil {
		out.OutcomeSummary = oas.NewOptNilString(pb.GetOutcomeSummary())
	} else {
		out.OutcomeSummary = oas.OptNilString{Null: true}
	}
	if pb.ReferralSpecialty != nil {
		out.ReferralSpecialty = oas.NewOptNilString(pb.GetReferralSpecialty())
	} else {
		out.ReferralSpecialty = oas.OptNilString{Null: true}
	}
	if pb.ReferralNotes != nil {
		out.ReferralNotes = oas.NewOptNilString(pb.GetReferralNotes())
	} else {
		out.ReferralNotes = oas.OptNilString{Null: true}
	}
	if pb.GetStartedAt() != nil && pb.GetStartedAt().IsValid() {
		out.StartedAt = oas.NewOptNilDateTime(pb.GetStartedAt().AsTime().UTC())
	} else {
		out.StartedAt = oas.OptNilDateTime{Null: true}
	}
	if pb.GetCompletedAt() != nil && pb.GetCompletedAt().IsValid() {
		out.CompletedAt = oas.NewOptNilDateTime(pb.GetCompletedAt().AsTime().UTC())
	} else {
		out.CompletedAt = oas.OptNilDateTime{Null: true}
	}
	return out
}
