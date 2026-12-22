package v1

import "time"

// PatientCheckedIn records the arrival of a patient into the clinic queue.
type PatientCheckedIn struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	DisplayName  string    `json:"display_name"`
	Reason       string    `json:"reason"`
	CheckedInAt  time.Time `json:"checked_in_at"`
}

func (PatientCheckedIn) isReceptionEvent() {}
