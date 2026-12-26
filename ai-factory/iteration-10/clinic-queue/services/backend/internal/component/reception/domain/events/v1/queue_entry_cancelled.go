package v1

import (
	"time"
	"uuid"
)

// QueueEntryCancelled is emitted when a queue entry is cancelled.
type QueueEntryCancelled struct {
	EntryID     uuid.UUID `json:"entry_id"`
	PatientID   uuid.UUID `json:"patient_id"`
	Reason      string    `json:"reason"`
	CancelledAt time.Time `json:"cancelled_at"`
}
