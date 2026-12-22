package commands

import "time"

// RecordClinicalNote is the published command to append a clinical note.
type RecordClinicalNote struct {
	ConsultationID string
	PatientID      string
	NoteText       string
	RecordedAt     time.Time
}
