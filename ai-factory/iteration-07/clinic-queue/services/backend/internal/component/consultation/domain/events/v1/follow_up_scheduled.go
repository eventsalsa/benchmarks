package v1

import "time"

type FollowUpScheduled struct {
	FollowUpID     string    `json:"follow_up_id"`
	ConsultationID string    `json:"consultation_id"`
	PatientID      string    `json:"patient_id"`
	ScheduledFor   time.Time `json:"scheduled_for"`
	Instructions   string    `json:"instructions"`
	ScheduledAt    time.Time `json:"scheduled_at"`
}

func (FollowUpScheduled) eventName() string { return "FollowUpScheduled" }
