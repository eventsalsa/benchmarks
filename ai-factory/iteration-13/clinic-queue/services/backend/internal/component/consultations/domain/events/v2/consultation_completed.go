package v2

import "time"

// ConsultationCompleted is emitted when an in-progress consultation finishes with an outcome code (v2 carries optional referral fields).
// ReferralNotes is encrypted at rest under patient_id (never placed in broker messages, reception, or logs).
type ConsultationCompleted struct {
	ConsultationID    string    `json:"consultation_id"`
	QueueID           string    `json:"queue_id"`
	EntryID           string    `json:"entry_id"`
	PatientID         string    `json:"patient_id"`
	OutcomeCode       string    `json:"outcome_code"`
	ReferralSpecialty *string   `json:"referral_specialty,omitempty"`
	ReferralNotes     *string   `json:"referral_notes,omitempty"`
	CompletedAt       time.Time `json:"completed_at"`
}
