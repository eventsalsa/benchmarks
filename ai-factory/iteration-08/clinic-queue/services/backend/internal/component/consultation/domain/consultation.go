package domain

import "clinic-queue/backend/internal/component/consultation/domain/events/v1"

// ConsultationState is the folded state of the consultation aggregate.
type ConsultationState struct {
	ConsultationID     string   `json:"consultation_id"`
	PatientID          string   `json:"patient_id"`
	Room               string   `json:"room"`
	PatientDisplayName string   `json:"patient_display_name"`
	Notes              []string `json:"notes"`
	Started            bool     `json:"started"`
	Completed          bool     `json:"completed"`
	Erased             bool     `json:"erased"`
}

// InitialConsultation returns the empty consultation aggregate state for a stream ID.
func InitialConsultation(streamID string) ConsultationState {
	return ConsultationState{ConsultationID: streamID}
}

// EvolveConsultation folds a consultation event into the aggregate state.
func EvolveConsultation(state ConsultationState, event v1.Event) ConsultationState {
	switch ev := event.(type) {
	case v1.ConsultationStarted:
		state.ConsultationID = ev.ConsultationID
		state.PatientID = ev.PatientID
		state.Room = ev.Room
		state.PatientDisplayName = ev.PatientDisplayName
		state.Started = true
	case v1.ClinicalNoteRecorded:
		state.Notes = append(state.Notes, ev.NoteText)
	case v1.ConsultationCompleted:
		state.Completed = true
	case v1.PatientRecordsErased:
		state.Erased = true
		state.PatientDisplayName = ""
		state.Notes = nil
	}
	return state
}
