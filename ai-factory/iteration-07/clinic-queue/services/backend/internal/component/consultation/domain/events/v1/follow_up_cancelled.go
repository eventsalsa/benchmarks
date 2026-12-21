package v1

import "time"

type FollowUpCancelled struct {
	FollowUpID  string    `json:"follow_up_id"`
	PatientID   string    `json:"patient_id"`
	ReasonCode  string    `json:"reason_code"`
	CancelledAt time.Time `json:"cancelled_at"`
}

func (FollowUpCancelled) eventName() string { return "FollowUpCancelled" }
