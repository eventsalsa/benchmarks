package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// StartConsultation dispatches StartConsultation to the command bus.
func (h *Handler) StartConsultation(
	ctx context.Context,
	req *ogenapi.StartConsultationRequest,
) (ogenapi.StartConsultationRes, error) {
	cmd := consultationcommands.StartConsultation{
		ConsultationID:     req.ConsultationID,
		PatientID:          req.PatientID,
		Room:               req.Room,
		PatientDisplayName: req.PatientDisplayName,
		StartedAt:          h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.StartConsultationNoContent{}, nil
}

// RecordClinicalNote dispatches RecordClinicalNote to the command bus.
func (h *Handler) RecordClinicalNote(
	ctx context.Context,
	req *ogenapi.RecordClinicalNoteRequest,
	params ogenapi.RecordClinicalNoteParams,
) (ogenapi.RecordClinicalNoteRes, error) {
	cmd := consultationcommands.RecordClinicalNote{
		ConsultationID: params.ConsultationId,
		PatientID:      req.PatientID,
		NoteText:       req.NoteText,
		RecordedAt:     h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.RecordClinicalNoteNoContent{}, nil
}

// CompleteConsultation dispatches CompleteConsultation to the command bus.
func (h *Handler) CompleteConsultation(
	ctx context.Context,
	params ogenapi.CompleteConsultationParams,
) (ogenapi.CompleteConsultationRes, error) {
	cmd := consultationcommands.CompleteConsultation{
		ConsultationID: params.ConsultationId,
		CompletedAt:    h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.CompleteConsultationNoContent{}, nil
}

// ErasePatientRecords dispatches ErasePatientRecords to the command bus.
func (h *Handler) ErasePatientRecords(
	ctx context.Context,
	params ogenapi.ErasePatientRecordsParams,
) (ogenapi.ErasePatientRecordsRes, error) {
	cmd := consultationcommands.ErasePatientRecords{
		PatientID: params.PatientId,
		ErasedAt:  h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.ErasePatientRecordsNoContent{}, nil
}

// GetConsultationSummary executes the consultation summary query.
func (h *Handler) GetConsultationSummary(
	ctx context.Context,
	params ogenapi.GetConsultationSummaryParams,
) (ogenapi.GetConsultationSummaryRes, error) {
	summary, err := query.Execute[consultationqueries.ConsultationSummary](
		ctx,
		h.queries,
		consultationqueries.GetConsultationSummary{ConsultationID: params.ConsultationId},
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.ConsultationSummary{
		ConsultationID:     summary.ConsultationID,
		PatientID:          summary.PatientID,
		Room:               summary.Room,
		PatientDisplayName: summary.PatientDisplayName,
		Notes:              summary.Notes,
		Completed:          summary.Completed,
		Erased:             summary.Erased,
	}, nil
}
