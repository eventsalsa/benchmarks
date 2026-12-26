package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	consultationCommands "github.com/clinic-queue/backend/internal/component/consultation/public/commands"
	consultationQueries "github.com/clinic-queue/backend/internal/component/consultation/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func (h *Handler) ListConsultations(ctx context.Context, params gen.ListConsultationsParams) ([]gen.ConsultationResponse, error) {
	var q consultationQueries.ListConsultationsV1
	if v, ok := params.EntryID.Get(); ok {
		q.EntryID = &v
	}
	if v, ok := params.PatientID.Get(); ok {
		q.PatientID = &v
	}
	items, err := query.Execute[[]consultationQueries.ConsultationDTO](ctx, h.queryBus, q)
	if err != nil {
		return nil, err
	}
	out := make([]gen.ConsultationResponse, len(items))
	for i, dto := range items {
		out[i] = toConsultationResponse(dto)
	}
	return out, nil
}

func (h *Handler) GetConsultation(ctx context.Context, params gen.GetConsultationParams) (*gen.ConsultationResponse, error) {
	dto, err := query.Execute[consultationQueries.ConsultationDTO](ctx, h.queryBus, consultationQueries.GetConsultationV1{
		ConsultationID: params.ConsultationId,
	})
	if err != nil {
		return nil, err
	}
	resp := toConsultationResponse(dto)
	return &resp, nil
}

func (h *Handler) RecordConsultation(ctx context.Context, req *gen.RecordConsultationRequest, params gen.RecordConsultationParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, consultationCommands.RecordConsultationV1{
		ConsultationID:   params.ConsultationId,
		ClinicianID:      req.ClinicianID,
		ClinicalNotes:    req.ClinicalNotes,
		DiagnosisSummary: req.DiagnosisSummary,
		RecordedAt:       time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.ConsultationId}, nil
}

func toConsultationResponse(dto consultationQueries.ConsultationDTO) gen.ConsultationResponse {
	return gen.ConsultationResponse{
		ConsultationID:   dto.ConsultationID,
		EntryID:          dto.EntryID,
		PatientID:        dto.PatientID,
		Room:             dto.Room,
		TriageReason:     dto.TriageReason,
		ClinicianID:      gen.NewOptString(dto.ClinicianID),
		ClinicalNotes:    gen.NewOptString(dto.ClinicalNotes),
		DiagnosisSummary: gen.NewOptString(dto.DiagnosisSummary),
		Status:           dto.Status,
		OpenedAt:         dto.OpenedAt,
		RecordedAt:       optNilDateTime(dto.RecordedAt),
		ErasedAt:         optNilDateTime(dto.ErasedAt),
	}
}
