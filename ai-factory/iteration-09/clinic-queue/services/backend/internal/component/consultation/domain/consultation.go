package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type ConsultationState struct {
	ConsultationID string
	PatientID      string
	ClinicianID    string
	Notes          string
	Diagnosis      string
	RecordedAt     time.Time
	Exists         bool
}

func InitialConsultationState(id string) ConsultationState {
	return ConsultationState{ConsultationID: id}
}

func EvolveConsultation(state ConsultationState, event any) ConsultationState {
	if ev, ok := event.(eventsv1.ConsultationRecorded); ok {
		if state.ConsultationID == "" {
			state.ConsultationID = ev.ConsultationID
		}
		state.PatientID = ev.PatientID
		state.ClinicianID = ev.ClinicianID
		state.Notes = ev.Notes
		state.Diagnosis = ev.Diagnosis
		state.RecordedAt = ev.RecordedAt
		state.Exists = true
	}
	return state
}

func FoldConsultationState(id string, events []any) ConsultationState {
	state := InitialConsultationState(id)
	for _, ev := range events {
		state = EvolveConsultation(state, ev)
	}
	return state
}
