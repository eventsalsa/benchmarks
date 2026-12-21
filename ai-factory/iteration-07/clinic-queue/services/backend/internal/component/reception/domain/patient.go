package domain

import v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"

// Patient is the state of a registered patient stream keyed by patient_id.
type Patient struct {
	PatientID    string
	FullName     string
	ContactPhone string
	RegisteredAt string
	UpdatedAt    string
	ErasedAt     string
	Registered   bool
	Erased       bool
}

func InitialPatient(patientID string) Patient {
	return Patient{PatientID: patientID}
}

func EvolvePatient(state Patient, event v1.Event) Patient {
	switch e := event.(type) {
	case v1.PatientRegistered:
		state.Registered = true
		state.FullName = e.FullName
		state.ContactPhone = e.ContactPhone
		state.RegisteredAt = e.RegisteredAt
		state.UpdatedAt = e.RegisteredAt
	case v1.PatientContactUpdated:
		state.ContactPhone = e.ContactPhone
		state.UpdatedAt = e.UpdatedAt
	case v1.PatientErased:
		state.Erased = true
		state.FullName = ""
		state.ContactPhone = ""
		state.ErasedAt = e.ErasedAt
		state.UpdatedAt = e.ErasedAt
	}
	return state
}
