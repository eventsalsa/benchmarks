package eventsv1

import "time"

// SpecialistReferralRecorded is emitted when reception records a specialist referral notice.
type SpecialistReferralRecorded struct {
	QueueEntryID      string    `json:"queue_entry_id"`
	PatientID         string    `json:"patient_id"`
	ConsultationID    string    `json:"consultation_id"`
	ReferralSpecialty string    `json:"referral_specialty"`
	RequestedAt       time.Time `json:"requested_at"`
}
