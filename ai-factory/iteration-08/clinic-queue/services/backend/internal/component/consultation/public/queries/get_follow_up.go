package queries

import "time"

// GetFollowUp is the published query for a follow-up's read-model view.
type GetFollowUp struct {
	FollowUpID string
}

// FollowUp is the presentation view of a follow-up directory entry.
type FollowUp struct {
	FollowUpID     string    `json:"follow_up_id"`
	PatientID      string    `json:"patient_id"`
	ConsultationID string    `json:"consultation_id"`
	Reason         string    `json:"reason"`
	ScheduledFor   time.Time `json:"scheduled_for"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	Status         string    `json:"status"`
}
