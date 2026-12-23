package queries

import "time"

type GetFollowUp struct {
	FollowUpID string
}

type FollowUpView struct {
	FollowUpID   string
	PatientID    string
	ClinicianID  string
	ScheduledFor time.Time
	ScheduledAt  time.Time
}
