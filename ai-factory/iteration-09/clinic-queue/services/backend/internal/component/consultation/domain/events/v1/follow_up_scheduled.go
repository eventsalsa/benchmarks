package v1

import "time"

// FollowUpScheduled records a follow-up appointment for an existing consultation patient.
type FollowUpScheduled struct {
	FollowUpID   string    `json:"follow_up_id"`
	PatientID    string    `json:"patient_id"`
	ClinicianID  string    `json:"clinician_id"`
	ScheduledFor time.Time `json:"scheduled_for"`
	ScheduledAt  time.Time `json:"scheduled_at"`
}
