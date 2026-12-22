package v1

import "time"

// PatientCalled records that a checked-in patient was called to an examination room.
type PatientCalled struct {
	QueueEntryID string    `json:"queue_entry_id"`
	PatientID    string    `json:"patient_id"`
	Room         string    `json:"room"`
	DisplayName  string    `json:"display_name"`
	CalledAt     time.Time `json:"called_at"`
}

func (PatientCalled) isReceptionEvent() {}
