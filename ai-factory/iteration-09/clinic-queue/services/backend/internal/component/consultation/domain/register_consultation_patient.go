package domain

import (
	"strings"
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type RegisterConsultationPatient struct {
	PatientID   string
	FullName    string
	DateOfBirth string
	Email       string
	Phone       string
	SyncedAt    time.Time
}

func DecideRegisterConsultationPatient(state ConsultationPatientState, cmd RegisterConsultationPatient) ([]any, error) {
	patientID := strings.TrimSpace(cmd.PatientID)
	if patientID == "" {
		return nil, ErrInvalidConsultationPatient
	}
	if state.Status == ConsultationPatientStatusErased {
		return nil, ErrConsultationPatientErased
	}
	if state.Status == ConsultationPatientStatusRegistered {
		return nil, nil
	}
	return []any{eventsv1.ConsultationPatientRegistered{
		PatientID:   patientID,
		FullName:    strings.TrimSpace(cmd.FullName),
		DateOfBirth: strings.TrimSpace(cmd.DateOfBirth),
		Email:       strings.ToLower(strings.TrimSpace(cmd.Email)),
		Phone:       strings.TrimSpace(cmd.Phone),
		SyncedAt:    cmd.SyncedAt,
	}}, nil
}
