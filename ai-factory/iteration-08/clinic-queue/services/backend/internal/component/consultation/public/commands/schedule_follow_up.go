package commands

import "time"

// ScheduleFollowUp is the published command to schedule a patient follow-up.
type ScheduleFollowUp struct {
	FollowUpID     string
	PatientID      string
	ConsultationID string
	Reason         string
	ScheduledFor   time.Time
	ScheduledAt    time.Time
}
