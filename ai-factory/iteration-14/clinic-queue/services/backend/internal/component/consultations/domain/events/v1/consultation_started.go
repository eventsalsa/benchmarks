package eventsv1

import "time"

// ConsultationStarted is emitted when a clinician starts an awaiting consultation.
type ConsultationStarted struct {
	ConsultationID string    `json:"consultation_id"`
	QueueEntryID   string    `json:"queue_entry_id"`
	PatientID      string    `json:"patient_id"`
	ClinicianID    string    `json:"clinician_id"`
	StartedAt      time.Time `json:"started_at"`
}
