package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
)

// PatientPrivacyRecord tracks whether GDPR erasure has been executed for a patient_id
// in consultations, decoupling erasure from individual consultation lifecycles.
type PatientPrivacyRecord struct {
	PatientID string
	Erased    bool
	ErasedAt  *time.Time
}

// EraseConsultationPatientData is the internal policy-driven erasure command.
type EraseConsultationPatientData struct {
	PatientID string
	ErasedAt  time.Time
}

// InitialPatientPrivacyRecord returns an empty initial privacy record.
func InitialPatientPrivacyRecord(patientID string) PatientPrivacyRecord {
	return PatientPrivacyRecord{PatientID: patientID}
}

// EvolvePatientPrivacyRecord applies erasure events to privacy state.
func EvolvePatientPrivacyRecord(s PatientPrivacyRecord, ev any) PatientPrivacyRecord {
	switch e := ev.(type) {
	case eventsv1.ConsultationPatientDataErased:
		erased := e.ErasedAt.UTC()
		s.PatientID = e.PatientID
		s.Erased = true
		s.ErasedAt = &erased
	}
	return s
}

// DecideEraseConsultationPatientData marks a patient erased idempotently (zero-event no-op on re-delivery).
func DecideEraseConsultationPatientData(s PatientPrivacyRecord, cmd EraseConsultationPatientData) ([]any, error) {
	if s.Erased {
		return nil, nil
	}
	if strings.TrimSpace(cmd.PatientID) == "" || cmd.ErasedAt.IsZero() {
		return nil, ErrInvalidConsultationInput
	}
	return []any{eventsv1.ConsultationPatientDataErased{
		PatientID: cmd.PatientID,
		ErasedAt:  cmd.ErasedAt.UTC(),
	}}, nil
}
