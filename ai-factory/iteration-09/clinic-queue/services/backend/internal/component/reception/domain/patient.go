package domain

import (
	"time"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
)

type PatientStatus string

const (
	PatientStatusInitial    PatientStatus = ""
	PatientStatusRegistered PatientStatus = "active"
	PatientStatusErased     PatientStatus = "erased"
)

type PatientState struct {
	PatientID    string
	Status       PatientStatus
	FullName     string
	DateOfBirth  string
	Email        string
	Phone        string
	RegisteredAt time.Time
	ErasedAt     time.Time
}

func InitialPatientState(id string) PatientState {
	return PatientState{PatientID: id}
}

func EvolvePatient(state PatientState, event any) PatientState {
	switch ev := event.(type) {
	case eventsv1.PatientRegistered:
		if state.PatientID == "" {
			state.PatientID = ev.PatientID
		}
		state.Status = PatientStatusRegistered
		state.FullName = ev.FullName
		state.DateOfBirth = ev.DateOfBirth
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.RegisteredAt = ev.RegisteredAt
	case eventsv1.PatientErased:
		state.Status = PatientStatusErased
		state.FullName = ""
		state.DateOfBirth = ""
		state.Email = ""
		state.Phone = ""
		state.ErasedAt = ev.ErasedAt
	}
	return state
}

func FoldPatientState(id string, events []any) PatientState {
	state := InitialPatientState(id)
	for _, ev := range events {
		state = EvolvePatient(state, ev)
	}
	return state
}
