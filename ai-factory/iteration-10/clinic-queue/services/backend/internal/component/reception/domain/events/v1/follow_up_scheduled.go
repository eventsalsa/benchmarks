package v1

import (
	"time"
	"uuid"
)

// FollowUpScheduled is emitted when a follow-up appointment is scheduled for an existing patient.
type FollowUpScheduled struct {
	FollowUpID   uuid.UUID `json:"follow_up_id"`
	PatientID    uuid.UUID `json:"patient_id"`
	ScheduledFor time.Time `json:"scheduled_for"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"created_at"`
}
