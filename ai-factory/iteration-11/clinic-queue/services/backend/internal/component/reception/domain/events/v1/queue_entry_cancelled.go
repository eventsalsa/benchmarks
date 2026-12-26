package eventsv1

import (
	"time"
	"uuid"
)

// QueueEntryCancelled records cancellation of a waiting or called queue entry.
type QueueEntryCancelled struct {
	EntryID     uuid.UUID `json:"entry_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
