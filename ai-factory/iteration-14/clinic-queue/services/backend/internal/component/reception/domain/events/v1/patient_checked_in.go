package eventsv1

import "time"

// PatientCheckedIn is emitted when a patient enters a clinic day's queue.
type PatientCheckedIn struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	ClinicDay    string    `json:"clinic_day"`
	QueueNumber  int64     `json:"queue_number"`
	Priority     string    `json:"priority"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
