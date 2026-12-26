package v1

import (
	"time"
	"uuid"
)

// FollowUpCancelled is emitted when a scheduled follow-up is cancelled.
type FollowUpCancelled struct {
	FollowUpID  uuid.UUID `json:"follow_up_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
