package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"
	"google.golang.org/protobuf/types/known/timestamppb"

	cmdv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	qv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/delivery/http/rest/gen"
)

func mapConsultation(v *qv1.ConsultationView) gen.ConsultationResponse {
	return gen.ConsultationResponse{
		ConsultationID:    v.GetConsultationId(),
		EntryID:           v.GetEntryId(),
		PatientID:         v.GetPatientId(),
		Room:              v.GetRoom(),
		Status:            v.GetStatus(),
		ClinicianID:       v.GetClinicianId(),
		Notes:             v.GetNotes(),
		Outcome:           v.GetOutcome(),
		PatientDataErased: v.GetPatientDataErased(),
		PreparedAt:        fmtTS(v.GetPreparedAt()),
		StartedAt:         optString(fmtTS(v.GetStartedAt())),
		CompletedAt:       optString(fmtTS(v.GetCompletedAt())),
		ErasedAt:          optString(fmtTS(v.GetErasedAt())),
	}
}

// ListConsultations lists consultations optionally filtered by patient_id and status (Clinician).
func (s *Server) ListConsultations(ctx context.Context, params gen.ListConsultationsParams) (gen.ListConsultationsRes, error) {
	pid := ""
	if params.PatientID.Set {
		pid = params.PatientID.Value
	}
	status := ""
	if params.Status.Set {
		status = params.Status.Value
	}
	list, err := query.Execute[*qv1.ConsultationListView](ctx, s.consultQuery, &qv1.ListConsultations{
		PatientId: pid,
		Status:    status,
	})
	if err != nil {
		return mapDomainError(err), nil
	}
	out := make([]gen.ConsultationResponse, 0, len(list.GetConsultations()))
	for _, c := range list.GetConsultations() {
		out = append(out, mapConsultation(c))
	}
	return &gen.ConsultationListResponse{Consultations: out}, nil
}

// GetConsultation returns consultation details (Clinician).
func (s *Server) GetConsultation(ctx context.Context, params gen.GetConsultationParams) (gen.GetConsultationRes, error) {
	view, err := query.Execute[*qv1.ConsultationView](ctx, s.consultQuery, &qv1.GetConsultation{ConsultationId: params.ConsultationID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapConsultation(view)
	return &resp, nil
}

// StartConsultation starts a prepared consultation (Clinician).
func (s *Server) StartConsultation(ctx context.Context, req *gen.StartConsultationRequest, params gen.StartConsultationParams) (gen.StartConsultationRes, error) {
	if err := s.consultCmd.Dispatch(ctx, &cmdv1.StartConsultation{
		ConsultationId: params.ConsultationID,
		ClinicianId:    req.ClinicianID,
		StartedAt:      timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.ConsultationView](ctx, s.consultQuery, &qv1.GetConsultation{ConsultationId: params.ConsultationID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapConsultation(view)
	return &resp, nil
}

// RecordConsultationNotes records encrypted clinical notes and optional outcome (Clinician).
func (s *Server) RecordConsultationNotes(ctx context.Context, req *gen.RecordConsultationNotesRequest, params gen.RecordConsultationNotesParams) (gen.RecordConsultationNotesRes, error) {
	outcome := ""
	if req.Outcome.Set {
		outcome = req.Outcome.Value
	}
	if err := s.consultCmd.Dispatch(ctx, &cmdv1.RecordConsultationNotes{
		ConsultationId: params.ConsultationID,
		Notes:          req.Notes,
		Outcome:        outcome,
		RecordedAt:     timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.ConsultationView](ctx, s.consultQuery, &qv1.GetConsultation{ConsultationId: params.ConsultationID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapConsultation(view)
	return &resp, nil
}

// CompleteConsultation completes an in-progress consultation (Clinician).
func (s *Server) CompleteConsultation(ctx context.Context, req gen.OptCompleteConsultationRequest, params gen.CompleteConsultationParams) (gen.CompleteConsultationRes, error) {
	outcome := ""
	if req.Set && req.Value.Outcome.Set {
		outcome = req.Value.Outcome.Value
	}
	if err := s.consultCmd.Dispatch(ctx, &cmdv1.CompleteConsultation{
		ConsultationId: params.ConsultationID,
		Outcome:        outcome,
		CompletedAt:    timestamppb.New(time.Now().UTC()),
	}); err != nil {
		return mapDomainError(err), nil
	}
	view, err := query.Execute[*qv1.ConsultationView](ctx, s.consultQuery, &qv1.GetConsultation{ConsultationId: params.ConsultationID})
	if err != nil {
		return mapDomainError(err), nil
	}
	resp := mapConsultation(view)
	return &resp, nil
}
