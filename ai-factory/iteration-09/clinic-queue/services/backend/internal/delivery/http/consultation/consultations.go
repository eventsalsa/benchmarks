package consultation

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
)

func (h *Handler) RecordConsultation(ctx context.Context, req *ogen.RecordConsultationRequest) (ogen.RecordConsultationRes, error) {
	consultationID := req.ConsultationId.Or("")
	if consultationID == "" {
		consultationID = uuid.NewString()
	}
	err := h.commands.Dispatch(ctx, publiccommands.RecordConsultation{
		ConsultationID: consultationID,
		PatientID:      req.PatientId,
		ClinicianID:    req.ClinicianId,
		Notes:          req.Notes,
		Diagnosis:      req.Diagnosis,
		RecordedAt:     h.now(),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	view, err := query.Execute[publicqueries.ConsultationView](ctx, h.queries, publicqueries.GetConsultation{ConsultationID: consultationID})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return consultationResponse(view), nil
}

func (h *Handler) GetConsultation(ctx context.Context, params ogen.GetConsultationParams) (ogen.GetConsultationRes, error) {
	view, err := query.Execute[publicqueries.ConsultationView](ctx, h.queries, publicqueries.GetConsultation{ConsultationID: params.ConsultationId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return consultationResponse(view), nil
}

func (h *Handler) ListPatientConsultations(ctx context.Context, params ogen.ListPatientConsultationsParams) (ogen.ListPatientConsultationsRes, error) {
	items, err := query.Execute[[]publicqueries.ConsultationSummaryView](ctx, h.queries, publicqueries.ListPatientConsultations{PatientID: params.PatientId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	summaries := make([]ogen.ConsultationSummary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, ogen.ConsultationSummary{
			ConsultationId: item.ConsultationID,
			PatientId:      item.PatientID,
			ClinicianId:    item.ClinicianID,
			RecordedAt:     item.RecordedAt,
		})
	}
	return &ogen.ConsultationListResponse{Consultations: summaries}, nil
}

func consultationResponse(view publicqueries.ConsultationView) *ogen.ConsultationResponse {
	return &ogen.ConsultationResponse{
		ConsultationId: view.ConsultationID,
		PatientId:      view.PatientID,
		ClinicianId:    view.ClinicianID,
		Notes:          view.Notes,
		Diagnosis:      view.Diagnosis,
		RecordedAt:     view.RecordedAt,
		Status:         view.Status,
	}
}
