package v1

import "time"

// ConsultationCompleted is emitted when an in-progress consultation finishes with an outcome code.
type ConsultationCompleted struct {
	ConsultationID string    `json:"consultation_id"`
	QueueID        string    `json:"queue_id"`
	EntryID        string    `json:"entry_id"`
	PatientID      string    `json:"patient_id"`
	OutcomeCode    string    `json:"outcome_code"`
	CompletedAt    time.Time `json:"completed_at"`
}
