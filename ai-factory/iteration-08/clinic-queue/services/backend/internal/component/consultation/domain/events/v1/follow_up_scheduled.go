package v1

import "time"

// FollowUpScheduled records a scheduled follow-up for a patient after a consultation.
type FollowUpScheduled struct {
	FollowUpID     string    `json:"follow_up_id"`
	PatientID      string    `json:"patient_id"`
	ConsultationID string    `json:"consultation_id"`
	Reason         string    `json:"reason"`
	ScheduledFor   time.Time `json:"scheduled_for"`
	ScheduledAt    time.Time `json:"scheduled_at"`
}

func (FollowUpScheduled) isConsultationEvent() {}
