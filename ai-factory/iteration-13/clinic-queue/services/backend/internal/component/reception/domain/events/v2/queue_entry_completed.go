package v2

import "time"

// QueueEntryCompleted is emitted when a called queue entry completes its consultation (v2 carries referral metadata).
// Historical v1 events upcast with ReferralRequested=false and ReferralSpecialty=nil.
type QueueEntryCompleted struct {
	QueueID           string    `json:"queue_id"`
	EntryID           string    `json:"entry_id"`
	PatientID         string    `json:"patient_id"`
	TicketNumber      string    `json:"ticket_number"`
	ReferralRequested bool      `json:"referral_requested"`
	ReferralSpecialty *string   `json:"referral_specialty,omitempty"`
	CompletedAt       time.Time `json:"completed_at"`
}
