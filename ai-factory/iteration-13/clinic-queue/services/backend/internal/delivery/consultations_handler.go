package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	conpublic "github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	commandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
	queriesv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	queriesv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v2"
	"github.com/example/clinic-queue/services/backend/internal/delivery/openapi"
	"github.com/example/clinic-queue/services/backend/internal/shared/auth"
)

// GetPatientProfile handles GET /v1/consultations/patients/{patientId}.
func (h *APIHandler) GetPatientProfile(ctx context.Context, params openapi.GetPatientProfileParams) (openapi.GetPatientProfileRes, error) {
	view, err := query.Execute[*queriesv1.PatientProfileView](ctx, h.queryBus, &queriesv1.GetPatientProfile{
		PatientId: params.PatientId.String(),
	})
	if err != nil {
		return (*openapi.GetPatientProfileNotFound)(ptr(errResp("not_found", "patient profile not found"))), nil
	}
	pid, err := uuid.Parse(view.GetPatientId())
	if err != nil {
		return (*openapi.GetPatientProfileNotFound)(ptr(errResp("not_found", "patient profile not found"))), nil
	}
	resp := &openapi.PatientProfileResponse{
		PatientID:   pid,
		FullName:    optNilString(view.FullName),
		DateOfBirth: optNilString(view.DateOfBirth),
		Erased:      view.GetErased(),
		RecordedAt:  optNilDateTimeNull(),
		ErasedAt:    optNilDateTimeNull(),
	}
	if view.GetRecordedAt() != nil {
		resp.RecordedAt = openapi.NewOptNilDateTime(view.GetRecordedAt().AsTime().UTC())
	}
	if view.GetErasedAt() != nil {
		resp.ErasedAt = openapi.NewOptNilDateTime(view.GetErasedAt().AsTime().UTC())
	}
	return resp, nil
}

// ListConsultations handles GET /v1/consultations.
func (h *APIHandler) ListConsultations(ctx context.Context, params openapi.ListConsultationsParams) (openapi.ListConsultationsRes, error) {
	view, err := query.Execute[*queriesv2.ConsultationListView](ctx, h.queryBus, &queriesv2.ListConsultations{
		PatientId:    params.PatientID.Value,
		StatusFilter: params.Status.Value,
		Limit:        params.Limit.Value,
		Offset:       params.Offset.Value,
	})
	if err != nil {
		return (*openapi.ListConsultationsBadRequest)(ptr(errResp("invalid_request", "invalid query"))), nil
	}
	items := make([]openapi.ConsultationResponse, 0, len(view.GetConsultations()))
	for _, c := range view.GetConsultations() {
		if mapped, ok := toConsultationResponse(c); ok {
			items = append(items, mapped)
		}
	}
	return &openapi.ConsultationListResponse{
		Consultations: items,
		Total:         view.GetTotal(),
	}, nil
}

// GetConsultation handles GET /v1/consultations/{consultationId}.
func (h *APIHandler) GetConsultation(ctx context.Context, params openapi.GetConsultationParams) (openapi.GetConsultationRes, error) {
	view, err := query.Execute[*queriesv2.ConsultationView](ctx, h.queryBus, &queriesv2.GetConsultation{
		ConsultationId: params.ConsultationId.String(),
	})
	if err != nil {
		return (*openapi.GetConsultationNotFound)(ptr(errResp("not_found", "consultation not found"))), nil
	}
	resp, ok := toConsultationResponse(view)
	if !ok {
		return (*openapi.GetConsultationNotFound)(ptr(errResp("not_found", "consultation not found"))), nil
	}
	return &resp, nil
}

// StartConsultation handles POST /v1/consultations/{consultationId}/start.
func (h *APIHandler) StartConsultation(ctx context.Context, params openapi.StartConsultationParams) (openapi.StartConsultationRes, error) {
	principal, ok := auth.PrincipalFromContext(ctx)
	if !ok || principal.Subject == "" {
		return (*openapi.StartConsultationUnauthorized)(ptr(errResp("unauthorized", "authentication required"))), nil
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.StartConsultation{
		ConsultationId: params.ConsultationId.String(),
		ClinicianId:    principal.Subject,
		StartedAt:      timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if errors.Is(err, conpublic.ErrNotFound) {
			return (*openapi.StartConsultationNotFound)(ptr(errResp("not_found", "consultation not found"))), nil
		}
		return (*openapi.StartConsultationConflict)(ptr(errResp("conflict", "consultation not pending"))), nil
	}
	return &openapi.StartConsultationNoContent{}, nil
}

// RecordConsultationNotes handles POST /v1/consultations/{consultationId}/notes.
func (h *APIHandler) RecordConsultationNotes(ctx context.Context, req *openapi.RecordNotesRequest, params openapi.RecordConsultationNotesParams) (openapi.RecordConsultationNotesRes, error) {
	var outcomeCode *string
	if req.OutcomeCode.Set && !req.OutcomeCode.Null {
		v := req.OutcomeCode.Value
		outcomeCode = &v
	}
	var outcomeSummary *string
	if req.OutcomeSummary.Set && !req.OutcomeSummary.Null {
		v := req.OutcomeSummary.Value
		outcomeSummary = &v
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv1.RecordConsultationNotes{
		ConsultationId: params.ConsultationId.String(),
		ClinicalNotes:  req.ClinicalNotes,
		OutcomeCode:    outcomeCode,
		OutcomeSummary: outcomeSummary,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrNotFound):
			return (*openapi.RecordConsultationNotesNotFound)(ptr(errResp("not_found", "consultation not found"))), nil
		case errors.Is(err, conpublic.ErrErased), errors.Is(err, conpublic.ErrConflict):
			return (*openapi.RecordConsultationNotesConflict)(ptr(errResp("conflict", "cannot record notes"))), nil
		default:
			return (*openapi.RecordConsultationNotesBadRequest)(ptr(errResp("invalid_request", "invalid notes"))), nil
		}
	}
	return &openapi.RecordConsultationNotesNoContent{}, nil
}

// CompleteConsultation handles POST /v1/consultations/{consultationId}/complete.
func (h *APIHandler) CompleteConsultation(ctx context.Context, req openapi.OptCompleteConsultationRequest, params openapi.CompleteConsultationParams) (openapi.CompleteConsultationRes, error) {
	var (
		outcomeCode       *string
		referralSpecialty *string
		referralNotes     *string
	)
	if req.Set {
		if req.Value.OutcomeCode.Set && !req.Value.OutcomeCode.Null {
			v := req.Value.OutcomeCode.Value
			outcomeCode = &v
		}
		if req.Value.ReferralSpecialty.Set && !req.Value.ReferralSpecialty.Null {
			v := req.Value.ReferralSpecialty.Value
			referralSpecialty = &v
		}
		if req.Value.ReferralNotes.Set && !req.Value.ReferralNotes.Null {
			v := req.Value.ReferralNotes.Value
			referralNotes = &v
		}
	}
	err := h.cmdBus.Dispatch(ctx, &commandsv2.CompleteConsultation{
		ConsultationId:    params.ConsultationId.String(),
		OutcomeCode:       outcomeCode,
		ReferralSpecialty: referralSpecialty,
		ReferralNotes:     referralNotes,
		CompletedAt:       timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		switch {
		case errors.Is(err, conpublic.ErrNotFound):
			return (*openapi.CompleteConsultationNotFound)(ptr(errResp("not_found", "consultation not found"))), nil
		case errors.Is(err, conpublic.ErrConflict):
			return (*openapi.CompleteConsultationConflict)(ptr(errResp("conflict", "consultation not in progress"))), nil
		default:
			return (*openapi.CompleteConsultationBadRequest)(ptr(errResp("invalid_request", "invalid completion request"))), nil
		}
	}
	return &openapi.CompleteConsultationNoContent{}, nil
}

func toConsultationResponse(c *queriesv2.ConsultationView) (openapi.ConsultationResponse, bool) {
	cid, err1 := uuid.Parse(c.GetConsultationId())
	eid, err2 := uuid.Parse(c.GetEntryId())
	pid, err3 := uuid.Parse(c.GetPatientId())
	if err1 != nil || err2 != nil || err3 != nil {
		return openapi.ConsultationResponse{}, false
	}
	resp := openapi.ConsultationResponse{
		ConsultationID:    cid,
		QueueID:           c.GetQueueId(),
		EntryID:           eid,
		PatientID:         pid,
		TicketNumber:      c.GetTicketNumber(),
		RoomCode:          c.GetRoomCode(),
		TriagePriority:    optNilString(c.TriagePriority),
		ClinicianID:       optNilString(c.ClinicianId),
		Status:            c.GetStatus(),
		ClinicalNotes:     optNilString(c.ClinicalNotes),
		OutcomeCode:       optNilString(c.OutcomeCode),
		OutcomeSummary:    optNilString(c.OutcomeSummary),
		ReferralSpecialty: optNilString(c.ReferralSpecialty),
		ReferralNotes:     optNilString(c.ReferralNotes),
		PatientErased:     c.GetPatientErased(),
		OpenedAt:          c.GetOpenedAt().AsTime().UTC(),
		StartedAt:         optNilDateTimeNull(),
		CompletedAt:       optNilDateTimeNull(),
		AbortedAt:         optNilDateTimeNull(),
	}
	if c.GetStartedAt() != nil {
		resp.StartedAt = openapi.NewOptNilDateTime(c.GetStartedAt().AsTime().UTC())
	}
	if c.GetCompletedAt() != nil {
		resp.CompletedAt = openapi.NewOptNilDateTime(c.GetCompletedAt().AsTime().UTC())
	}
	if c.GetAbortedAt() != nil {
		resp.AbortedAt = openapi.NewOptNilDateTime(c.GetAbortedAt().AsTime().UTC())
	}
	return resp, true
}
