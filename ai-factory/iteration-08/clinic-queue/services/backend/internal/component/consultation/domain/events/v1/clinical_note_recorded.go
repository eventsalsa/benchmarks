package v1

import "time"

// ClinicalNoteRecorded records an encrypted clinical note for a consultation.
type ClinicalNoteRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	NoteText       string    `json:"note_text"`
	RecordedAt     time.Time `json:"recorded_at"`
}

func (ClinicalNoteRecorded) isConsultationEvent() {}
