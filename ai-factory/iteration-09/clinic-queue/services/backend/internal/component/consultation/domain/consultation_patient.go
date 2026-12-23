package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
)

type ConsultationPatientStatus string

const (
	ConsultationPatientStatusInitial    ConsultationPatientStatus = ""
	ConsultationPatientStatusRegistered ConsultationPatientStatus = "registered"
	ConsultationPatientStatusErased     ConsultationPatientStatus = "erased"
)

type ConsultationPatientState struct {
	PatientID   string
	Status      ConsultationPatientStatus
	FullName    string
	DateOfBirth string
	Email       string
	Phone       string
	SyncedAt    time.Time
	ErasedAt    time.Time
}

func InitialConsultationPatientState(id string) ConsultationPatientState {
	return ConsultationPatientState{PatientID: id}
}

func EvolveConsultationPatient(state ConsultationPatientState, event any) ConsultationPatientState {
	switch ev := event.(type) {
	case eventsv1.ConsultationPatientRegistered:
		if state.PatientID == "" {
			state.PatientID = ev.PatientID
		}
		state.Status = ConsultationPatientStatusRegistered
		state.FullName = ev.FullName
		state.DateOfBirth = ev.DateOfBirth
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.SyncedAt = ev.SyncedAt
	case eventsv1.ConsultationPatientErased:
		state.Status = ConsultationPatientStatusErased
		state.FullName = ""
		state.DateOfBirth = ""
		state.Email = ""
		state.Phone = ""
		state.ErasedAt = ev.ErasedAt
	}
	return state
}

func FoldConsultationPatientState(id string, events []any) ConsultationPatientState {
	state := InitialConsultationPatientState(id)
	for _, ev := range events {
		state = EvolveConsultationPatient(state, ev)
	}
	return state
}
