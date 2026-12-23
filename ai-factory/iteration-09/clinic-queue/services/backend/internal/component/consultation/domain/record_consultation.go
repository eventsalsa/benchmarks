package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type RecordConsultation struct {
	ConsultationID string
	PatientID      string
	ClinicianID    string
	Notes          string
	Diagnosis      string
	RecordedAt     time.Time
}

func ValidateRecordConsultation(cmd RecordConsultation) error {
	if strings.TrimSpace(cmd.ConsultationID) == "" ||
		strings.TrimSpace(cmd.PatientID) == "" ||
		strings.TrimSpace(cmd.ClinicianID) == "" ||
		strings.TrimSpace(cmd.Notes) == "" ||
		strings.TrimSpace(cmd.Diagnosis) == "" ||
		cmd.RecordedAt.IsZero() {
		return ErrInvalidConsultation
	}
	return nil
}

func DecideRecordConsultation(state ConsultationState, cmd RecordConsultation) ([]any, error) {
	if state.Exists {
		return nil, ErrConsultationAlreadyExists
	}
	if err := ValidateRecordConsultation(cmd); err != nil {
		return nil, err
	}
	consultationID := strings.TrimSpace(cmd.ConsultationID)
	patientID := strings.TrimSpace(cmd.PatientID)
	clinicianID := strings.TrimSpace(cmd.ClinicianID)
	return []any{eventsv1.ConsultationRecorded{
		ConsultationID: consultationID,
		PatientID:      patientID,
		ClinicianID:    clinicianID,
		Notes:          cmd.Notes,
		Diagnosis:      cmd.Diagnosis,
		RecordedAt:     cmd.RecordedAt,
	}}, nil
}
