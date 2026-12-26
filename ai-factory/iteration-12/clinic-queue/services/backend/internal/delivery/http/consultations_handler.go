package httpapi

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	conscmd "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	consqry "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/oas"
)

func (h *Handler) StartConsultation(ctx context.Context, req *oas.StartConsultationRequest) (*oas.ConsultationResponse, error) {
	if err := h.cmdBus.Dispatch(ctx, &conscmd.StartConsultation{
		ConsultationId: req.ConsultationID.String(),
		TicketId:       req.TicketID.String(),
		PatientId:      req.PatientID.String(),
		ClinicianId:    req.ClinicianID.String(),
		StartedAt:      timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return nil, err
	}
	h.logger.Info("consultation started",
		"consultation_id", req.ConsultationID.String(),
		"ticket_id", req.TicketID.String(),
		"patient_id", req.PatientID.String(),
	)
	return h.GetConsultation(ctx, oas.GetConsultationParams{ConsultationID: req.ConsultationID})
}

func (h *Handler) GetConsultation(ctx context.Context, params oas.GetConsultationParams) (*oas.ConsultationResponse, error) {
	view, err := query.Execute[*consqry.ConsultationView](ctx, h.qryBus, &consqry.GetConsultation{
		ConsultationId: params.ConsultationID.String(),
	})
	if err != nil {
		return nil, err
	}
	return toConsultationResponse(view), nil
}

func (h *Handler) RecordConsultationNotes(ctx context.Context, req *oas.RecordNotesRequest, params oas.RecordConsultationNotesParams) error {
	if err := h.cmdBus.Dispatch(ctx, &conscmd.RecordConsultationNotes{
		ConsultationId: params.ConsultationID.String(),
		Notes:          req.Notes,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("consultation notes recorded", "consultation_id", params.ConsultationID.String())
	return nil
}

func (h *Handler) RecordConsultationOutcome(ctx context.Context, req *oas.RecordOutcomeRequest, params oas.RecordConsultationOutcomeParams) error {
	if err := h.cmdBus.Dispatch(ctx, &conscmd.RecordConsultationOutcome{
		ConsultationId: params.ConsultationID.String(),
		OutcomeCode:    req.OutcomeCode,
		Summary:        req.Summary,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("consultation outcome recorded", "consultation_id", params.ConsultationID.String(), "outcome_code", req.OutcomeCode)
	return nil
}

func (h *Handler) CompleteConsultation(ctx context.Context, params oas.CompleteConsultationParams) error {
	if err := h.cmdBus.Dispatch(ctx, &conscmd.CompleteConsultation{
		ConsultationId: params.ConsultationID.String(),
		CompletedAt:    timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return err
	}
	h.logger.Info("consultation completed", "consultation_id", params.ConsultationID.String())
	return nil
}

func (h *Handler) ListConsultationsByPatient(ctx context.Context, params oas.ListConsultationsByPatientParams) (*oas.ConsultationListResponse, error) {
	view, err := query.Execute[*consqry.ConsultationListView](ctx, h.qryBus, &consqry.ListConsultationsByPatient{
		PatientId: params.PatientID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]oas.ConsultationResponse, 0, len(view.GetConsultations()))
	for _, c := range view.GetConsultations() {
		out = append(out, *toConsultationResponse(c))
	}
	return &oas.ConsultationListResponse{Consultations: out}, nil
}

func toConsultationResponse(v *consqry.ConsultationView) *oas.ConsultationResponse {
	cid, _ := uuid.Parse(v.GetConsultationId())
	tid, _ := uuid.Parse(v.GetTicketId())
	pid, _ := uuid.Parse(v.GetPatientId())
	clinID, _ := uuid.Parse(v.GetClinicianId())
	res := &oas.ConsultationResponse{
		ConsultationID: cid,
		TicketID:       tid,
		PatientID:      pid,
		ClinicianID:    clinID,
		Status:         v.GetStatus(),
		Notes:          v.GetNotes(),
		OutcomeCode:    v.GetOutcomeCode(),
		Summary:        v.GetSummary(),
		PatientErased:  v.GetPatientErased(),
	}
	if v.GetStartedAt() != nil && v.GetStartedAt().IsValid() {
		res.StartedAt = oas.NewOptDateTime(v.GetStartedAt().AsTime().UTC())
	}
	if v.GetCompletedAt() != nil && v.GetCompletedAt().IsValid() {
		res.CompletedAt = oas.NewOptDateTime(v.GetCompletedAt().AsTime().UTC())
	}
	if v.GetErasedAt() != nil && v.GetErasedAt().IsValid() {
		res.ErasedAt = oas.NewOptDateTime(v.GetErasedAt().AsTime().UTC())
	}
	return res
}
