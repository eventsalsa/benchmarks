package commands

import "time"

type ScheduleFollowUp struct {
	FollowUpID   string
	PatientID    string
	ClinicianID  string
	ScheduledFor time.Time
	ScheduledAt  time.Time
}
