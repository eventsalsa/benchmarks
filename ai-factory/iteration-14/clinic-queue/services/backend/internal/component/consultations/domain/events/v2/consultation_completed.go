package eventsv2

import "time"

// ConsultationCompleted is emitted when a clinician completes a consultation.
type ConsultationCompleted struct {
	ConsultationID    string    `json:"consultation_id"`
	QueueEntryID      string    `json:"queue_entry_id"`
	PatientID         string    `json:"patient_id"`
	ClinicianID       string    `json:"clinician_id"`
	OutcomeCode       string    `json:"outcome_code"`
	ReferralSpecialty *string   `json:"referral_specialty,omitempty"`
	ReferralNotes     *string   `json:"referral_notes,omitempty"`
	CompletedAt       time.Time `json:"completed_at"`
}
