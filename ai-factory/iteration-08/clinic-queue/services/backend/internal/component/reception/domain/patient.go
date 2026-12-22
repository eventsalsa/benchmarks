package domain

import "clinic-queue/backend/internal/component/reception/domain/events/v1"

// PatientState is the folded state of the patient aggregate.
type PatientState struct {
	PatientID   string `json:"patient_id"`
	Registered  bool   `json:"registered"`
	FullName    string `json:"full_name"`
	ContactInfo string `json:"contact_info"`
	Erased      bool   `json:"erased"`
}

// InitialPatient returns the empty patient aggregate state for a stream ID.
func InitialPatient(streamID string) PatientState {
	return PatientState{PatientID: streamID}
}

// EvolvePatient folds a reception event into the patient aggregate state.
func EvolvePatient(state PatientState, event v1.Event) PatientState {
	switch ev := event.(type) {
	case v1.PatientRegistered:
		state.Registered = true
		state.FullName = ev.FullName
		state.ContactInfo = ev.ContactInfo
		state.Erased = false
	case v1.PatientContactUpdated:
		state.ContactInfo = ev.ContactInfo
	case v1.PatientErased:
		state.Erased = true
		state.FullName = ""
		state.ContactInfo = ""
	}
	return state
}
