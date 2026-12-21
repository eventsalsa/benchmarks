package domain

import (
	"time"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// Patient is the aggregate state for a single registered patient.
type Patient struct {
	PatientID    string
	FullName     string
	Email        string
	Phone        string
	RegisteredAt time.Time
	Registered   bool
	Erased       bool
	ErasedAt     time.Time
}

// InitialPatient returns the empty state for a new patient stream.
func InitialPatient(id string) Patient {
	return Patient{PatientID: id}
}

// EvolvePatient folds a reception domain event into the patient state.
func EvolvePatient(state Patient, event any) Patient {
	switch ev := event.(type) {
	case eventsv1.PatientRegistered:
		state.PatientID = ev.PatientID
		state.FullName = ev.FullName
		state.Email = ev.Email
		state.Phone = ev.Phone
		state.RegisteredAt = ev.RegisteredAt
		state.Registered = true
	case eventsv1.PatientErased:
		state.PatientID = ev.PatientID
		state.FullName = ""
		state.Email = ""
		state.Phone = ""
		state.Erased = true
		state.ErasedAt = ev.ErasedAt
	}
	return state
}
