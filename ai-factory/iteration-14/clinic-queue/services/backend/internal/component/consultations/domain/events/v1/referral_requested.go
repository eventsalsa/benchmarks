package eventsv1

import "time"

// ReferralRequested is emitted when a referred consultation is completed (zero PII — never referral_notes).
type ReferralRequested struct {
	ConsultationID    string    `json:"consultation_id"`
	QueueEntryID      string    `json:"queue_entry_id"`
	PatientID         string    `json:"patient_id"`
	ReferralSpecialty string    `json:"referral_specialty"`
	RequestedBy       string    `json:"requested_by"`
	RequestedAt       time.Time `json:"requested_at"`
}
