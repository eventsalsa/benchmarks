package eventsv1

import "time"

// ConsultationNoteRecorded is emitted when a clinician records an encrypted note.
type ConsultationNoteRecorded struct {
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ClinicianID    string    `json:"clinician_id"`
	NoteText       string    `json:"note_text"`
	RecordedAt     time.Time `json:"recorded_at"`
}
