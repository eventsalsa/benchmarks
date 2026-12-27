package v1

import "time"

// ConsultationAborted is emitted when a pending consultation is aborted due to queue cancellation or no-show.
type ConsultationAborted struct {
	ConsultationID string    `json:"consultation_id"`
	QueueID        string    `json:"queue_id"`
	EntryID        string    `json:"entry_id"`
	PatientID      string    `json:"patient_id"`
	Reason         string    `json:"reason"`
	AbortedAt      time.Time `json:"aborted_at"`
}
