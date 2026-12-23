package v1

import "time"

// PatientCheckedIn records a patient joining the queue at a location.
type PatientCheckedIn struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	LocationID   string    `json:"location_id"`
	TicketNumber int64     `json:"ticket_number"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}
