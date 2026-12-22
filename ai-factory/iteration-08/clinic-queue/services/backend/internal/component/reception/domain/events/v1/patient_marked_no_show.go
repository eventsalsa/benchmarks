package v1

import "time"

// PatientMarkedNoShow records that a called patient failed to attend.
type PatientMarkedNoShow struct {
	QueueEntryID string    `json:"queue_entry_id"`
	MarkedAt     time.Time `json:"marked_at"`
}

func (PatientMarkedNoShow) isReceptionEvent() {}
