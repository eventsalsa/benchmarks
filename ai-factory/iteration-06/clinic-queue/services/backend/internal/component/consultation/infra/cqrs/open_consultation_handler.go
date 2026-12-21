package cqrs

import (
	"context"

	"clinicqueue/internal/component/consultation/domain"
	"clinicqueue/internal/component/consultation/infra/persistence"
	"clinicqueue/internal/component/consultation/public"
)

// OpenConsultationHandler handles internal OpenConsultation commands dispatched
// by PatientCalledPolicy.
type OpenConsultationHandler struct {
	repo *persistence.ConsultationRepository
}

// NewOpenConsultationHandler constructs the OpenConsultation command handler.
func NewOpenConsultationHandler(repo *persistence.ConsultationRepository) *OpenConsultationHandler {
	if repo == nil {
		panic("consultation cqrs: repository is required")
	}
	return &OpenConsultationHandler{repo: repo}
}

// Handle opens a consultation once; redelivery is an idempotent no-op.
func (h *OpenConsultationHandler) Handle(ctx context.Context, cmd domain.OpenConsultation) error {
	consultationID, okConsultation := canonicalUUID(cmd.ConsultationID)
	visitID, okVisit := canonicalUUID(cmd.VisitID)
	patientID, okPatient := canonicalUUID(cmd.PatientID)
	clinicID, okClinic := canonicalUUID(cmd.ClinicID)
	if !okConsultation || !okVisit || !okPatient || !okClinic {
		return public.ErrConsultationNotFound
	}
	canonical := domain.OpenConsultation{
		ConsultationID: consultationID,
		VisitID:        visitID,
		PatientID:      patientID,
		ClinicID:       clinicID,
		Room:           cmd.Room,
		OpenedAt:       cmd.OpenedAt,
	}
	_, err := h.repo.Execute(ctx, canonical.ConsultationID, func(state domain.Consultation) ([]any, error) {
		return domain.DecideOpenConsultation(state, canonical)
	}, persistence.ConsultationHooks{})
	return MapError(err)
}
